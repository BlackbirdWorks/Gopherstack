package athena

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/labstack/echo/v5"
)

const (
	resultStreamContentType = "application/vnd.apache.arrow.stream"
	resultStreamBatchRows   = 1000
	errTypeRangeNotSat      = "RangeNotSatisfiableException"
)

// ErrRangeNotSatisfiable is returned when a Range header lies outside the result stream.
var ErrRangeNotSatisfiable = errors.New(errTypeRangeNotSat)

func arrowTypeFor(athenaType string) arrow.DataType {
	switch strings.ToLower(athenaType) {
	case typeBoolean:
		return arrow.FixedWidthTypes.Boolean
	case "tinyint":
		return arrow.PrimitiveTypes.Int8
	case "smallint":
		return arrow.PrimitiveTypes.Int16
	case "integer", typeInt:
		return arrow.PrimitiveTypes.Int32
	case typeBigint:
		return arrow.PrimitiveTypes.Int64
	case "float", "real":
		return arrow.PrimitiveTypes.Float32
	case typeDouble:
		return arrow.PrimitiveTypes.Float64
	default:
		return arrow.BinaryTypes.String
	}
}

// appendCell parses a string-encoded cell into the builder; false means the cell does not fit the column type.
func appendCell(bld array.Builder, cell string) bool {
	switch v := bld.(type) {
	case *array.BooleanBuilder:
		x, err := strconv.ParseBool(cell)
		v.Append(x)

		return err == nil
	case *array.Int8Builder:
		x, err := strconv.ParseInt(cell, 10, 8)
		v.Append(int8(x))

		return err == nil
	case *array.Int16Builder:
		x, err := strconv.ParseInt(cell, 10, 16)
		v.Append(int16(x))

		return err == nil
	case *array.Int32Builder:
		x, err := strconv.ParseInt(cell, 10, 32)
		v.Append(int32(x))

		return err == nil
	case *array.Int64Builder:
		x, err := strconv.ParseInt(cell, 10, 64)
		v.Append(x)

		return err == nil
	case *array.Float32Builder:
		x, err := strconv.ParseFloat(cell, 32)
		v.Append(float32(x))

		return err == nil
	case *array.Float64Builder:
		x, err := strconv.ParseFloat(cell, 64)
		v.Append(x)

		return err == nil
	case *array.StringBuilder:
		v.Append(cell)

		return true
	}

	return false
}

func isNullCell(res *sqlResult, r, c int) bool {
	return r < len(res.nulls) && c < len(res.nulls[r]) && res.nulls[r][c]
}

// columnFits reports whether every non-NULL cell of column c parses as dt.
func columnFits(res *sqlResult, c int, dt arrow.DataType, pool memory.Allocator) bool {
	if dt.ID() == arrow.STRING {
		return true
	}

	bld := array.NewBuilder(pool, dt)
	defer bld.Release()

	for r, row := range res.rows {
		if isNullCell(res, r, c) || c >= len(row) {
			continue
		}

		if !appendCell(bld, row[c]) {
			return false
		}
	}

	return true
}

// encodeResultArrow renders a result set as an Arrow IPC stream; unparsable columns fall back to string.
func encodeResultArrow(res *sqlResult) ([]byte, error) {
	pool := memory.NewGoAllocator()
	fields := make([]arrow.Field, len(res.columns))

	for c, col := range res.columns {
		dt := arrowTypeFor(col.typ)
		if !columnFits(res, c, dt, pool) {
			dt = arrow.BinaryTypes.String
		}

		fields[c] = arrow.Field{Name: col.name, Type: dt, Nullable: true}
	}

	schema := arrow.NewSchema(fields, nil)

	var buf bytes.Buffer

	w := ipc.NewWriter(&buf, ipc.WithSchema(schema), ipc.WithAllocator(pool))

	for start := 0; start < len(res.rows) || start == 0; start += resultStreamBatchRows {
		end := min(start+resultStreamBatchRows, len(res.rows))

		if err := writeBatch(w, schema, res, start, end, pool); err != nil {
			_ = w.Close()

			return nil, err
		}

		if end >= len(res.rows) {
			break
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func writeBatch(w *ipc.Writer, schema *arrow.Schema, res *sqlResult, start, end int, pool memory.Allocator) error {
	rb := array.NewRecordBuilder(pool, schema)
	defer rb.Release()

	for c := range res.columns {
		bld := rb.Field(c)

		for r := start; r < end; r++ {
			if isNullCell(res, r, c) || c >= len(res.rows[r]) {
				bld.AppendNull()

				continue
			}

			appendCell(bld, res.rows[r][c])
		}
	}

	rec := rb.NewRecordBatch()
	defer rec.Release()

	return w.Write(rec)
}

// ResultStream returns a finished query's results as an Arrow IPC stream.
func (b *InMemoryBackend) ResultStream(id string) ([]byte, error) {
	qe, err := b.GetQueryExecution(id)
	if err != nil {
		return nil, err
	}

	if err = queryResultsReadyErr(qe.Status.State); err != nil {
		return nil, err
	}

	b.mu.RLock("ResultStream")
	res, ok := b.queryResults[id]
	b.mu.RUnlock()

	if !ok {
		res = &sqlResult{}
	}

	return encodeResultArrow(res)
}

// byteRange resolves a "bytes=N-M" header against a body of total bytes.
func byteRange(header string, total int) (int, int, error) {
	spec, ok := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return 0, 0, fmt.Errorf("%w: Range must be of the form bytes=N-M", ErrValidation)
	}

	from, to, ok := strings.Cut(spec, "-")
	if !ok {
		return 0, 0, fmt.Errorf("%w: Range must be of the form bytes=N-M", ErrValidation)
	}

	if from == "" {
		n, err := strconv.Atoi(to)
		if err != nil || n <= 0 {
			return 0, 0, fmt.Errorf("%w: Range must be of the form bytes=N-M", ErrValidation)
		}

		if total == 0 {
			return 0, 0, fmt.Errorf("%w: the result stream is empty", ErrRangeNotSatisfiable)
		}

		return max(total-n, 0), total - 1, nil
	}

	start, err := strconv.Atoi(from)
	if err != nil || start < 0 {
		return 0, 0, fmt.Errorf("%w: Range must be of the form bytes=N-M", ErrValidation)
	}

	end := total - 1

	if to != "" {
		if end, err = strconv.Atoi(to); err != nil || end < start {
			return 0, 0, fmt.Errorf("%w: Range must be of the form bytes=N-M", ErrValidation)
		}
	}

	if start >= total {
		return 0, 0, fmt.Errorf(
			"%w: Range starts beyond the %d bytes of the result stream",
			ErrRangeNotSatisfiable,
			total,
		)
	}

	return start, min(end, total-1), nil
}

func (h *Handler) serveResultStream(c *echo.Context, labels map[string]string) error {
	r := c.Request()

	data, err := h.Backend.ResultStream(labels["QueryExecutionId"])
	if err != nil {
		return h.writeRESTError(r.Context(), c, "GetQueryResultStream", err)
	}

	resp := c.Response()
	resp.Header().Set("Accept-Ranges", "bytes")

	rng := r.Header.Get("Range")
	if rng == "" {
		return c.Blob(http.StatusOK, resultStreamContentType, data)
	}

	start, end, err := byteRange(rng, len(data))
	if err != nil {
		return h.writeRESTError(r.Context(), c, "GetQueryResultStream", err)
	}

	resp.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))

	return c.Blob(http.StatusPartialContent, resultStreamContentType, data[start:end+1])
}
