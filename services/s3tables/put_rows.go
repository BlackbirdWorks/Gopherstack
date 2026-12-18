package s3tables

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // PutRows accepts SHA1 as a payload checksum algorithm
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"hash"
	"hash/crc32"
	"hash/crc64"
	"math"
	"net/http"
	"strings"

	"github.com/iskorotkov/avro/v2/ocf"

	"github.com/blackbirdworks/gopherstack/pkgs/awserr"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	defaultChannelID  = "default"
	maxPutRowsBytes   = 50 << 20
	maxPutRowsRows    = 100000
	payloadFormatJSON = "JSON"
	payloadFormatAvro = "AVRO"
	checksumHeaderPfx = "X-Amz-Checksum-"
	crc64NVMEPoly     = uint64(0x9a6c9329ac4bc9b5)
	channelStateAct   = "active"
)

// ErrInvalidRows is returned when a PutRows request is malformed or its rows do not match the table schema.
var ErrInvalidRows = awserr.New("BadRequestException", awserr.ErrInvalidParameter)

var crc32cTable = crc32.MakeTable(crc32.Castagnoli) //nolint:gochecknoglobals // lookup table

var crc64NVMETable = crc64.MakeTable(crc64NVMEPoly) //nolint:gochecknoglobals // lookup table

// ChannelInfo is the observable state of a PutRows channel.
type ChannelInfo struct {
	State        string
	BufferedRows int64
}

func newChecksumHash(algo string) hash.Hash {
	switch algo {
	case "CRC32":
		return crc32.NewIEEE()
	case "CRC32C":
		return crc32.New(crc32cTable)
	case "CRC64NVME":
		return crc64.New(crc64NVMETable)
	case "SHA1":
		return sha1.New() //nolint:gosec // checksum algorithm, not a security use
	case "SHA256":
		return sha256.New()
	}

	return nil
}

func checksumB64(h hash.Hash) string {
	if h32, ok := h.(hash.Hash32); ok {
		var b [4]byte

		binary.BigEndian.PutUint32(b[:], h32.Sum32())

		return base64.StdEncoding.EncodeToString(b[:])
	}

	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// verifyPayloadChecksum requires at least one x-amz-checksum-* header and verifies each against the payload.
func verifyPayloadChecksum(hdr http.Header, payload []byte) error {
	found := false

	for name, vals := range hdr {
		if !strings.HasPrefix(name, checksumHeaderPfx) || len(vals) == 0 {
			continue
		}

		algo := strings.ToUpper(strings.TrimPrefix(name, checksumHeaderPfx))

		h := newChecksumHash(algo)
		if h == nil {
			continue
		}

		found = true

		_, _ = h.Write(payload)

		if checksumB64(h) != vals[0] {
			return fmt.Errorf("%w: the %s checksum does not match the payload", ErrInvalidRows, algo)
		}
	}

	if !found {
		return fmt.Errorf("%w: each PutRows request must include a payload checksum", ErrInvalidRows)
	}

	return nil
}

type rowColumn struct {
	typ      any
	name     string
	required bool
}

func tableColumns(t *Table) ([]rowColumn, error) {
	src, _ := t.Metadata[metaKeyIceberg].(map[string]any)

	schema, _ := src["schemaV2"].(map[string]any)
	if schema == nil {
		schema, _ = src["schema"].(map[string]any)
	}

	fields := asMapSlice(schema[metaKeyFields])
	if len(fields) == 0 {
		return nil, fmt.Errorf("%w: table %q has no schema to write rows against", ErrInvalidRows, t.Name)
	}

	cols := make([]rowColumn, 0, len(fields))

	for _, f := range fields {
		name, _ := f["name"].(string)
		req, _ := f["required"].(bool)
		cols = append(cols, rowColumn{name: name, typ: f["type"], required: req})
	}

	return cols, nil
}

func decodeJSONRows(payload []byte) ([]map[string]any, error) {
	var rows []map[string]any

	for i, line := range bytes.Split(payload, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}

		var row map[string]any
		if err := json.Unmarshal(line, &row, jsonx.V1()); err != nil || row == nil {
			return nil, fmt.Errorf("%w: line %d is not a JSON object", ErrInvalidRows, i+1)
		}

		rows = append(rows, row)
	}

	return rows, nil
}

func decodeAvroRows(payload []byte) ([]map[string]any, error) {
	dec, err := ocf.NewDecoder(bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("%w: payload is not an Avro object container file: %w", ErrInvalidRows, err)
	}

	var rows []map[string]any

	for dec.HasNext() {
		var row map[string]any
		if err = dec.Decode(&row); err != nil {
			return nil, fmt.Errorf("%w: invalid Avro record: %w", ErrInvalidRows, err)
		}

		for k, v := range row {
			row[k] = unwrapAvroUnion(v)
		}

		rows = append(rows, row)
	}

	if err = dec.Error(); err != nil {
		return nil, fmt.Errorf("%w: invalid Avro payload: %w", ErrInvalidRows, err)
	}

	return rows, nil
}

func unwrapAvroUnion(v any) any {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 1 {
		return v
	}

	for k, inner := range m {
		switch k {
		case "int", "long", "string", "boolean", "float", "double", "bytes":
			return inner
		}
	}

	return v
}

func decodeRows(format string, payload []byte) ([]map[string]any, error) {
	switch format {
	case payloadFormatJSON:
		return decodeJSONRows(payload)
	case payloadFormatAvro:
		return decodeAvroRows(payload)
	}

	return nil, fmt.Errorf("%w: payloadFormat must be JSON or AVRO", ErrInvalidRows)
}

func isWholeNumber(v any) bool {
	switch n := v.(type) {
	case float64:
		return n == math.Trunc(n) && !math.IsInf(n, 0)
	case int, int32, int64, uint, uint32, uint64:
		return true
	}

	return false
}

func isNumber(v any) bool {
	switch v.(type) {
	case float64, float32, int, int32, int64, uint, uint32, uint64:
		return true
	}

	return false
}

func valueMatchesType(typ, v any) bool {
	name, ok := typ.(string)
	if !ok {
		return true
	}

	switch {
	case name == "boolean":
		_, isBool := v.(bool)

		return isBool
	case name == "int" || name == "long":
		return isWholeNumber(v)
	case name == "float" || name == "double":
		return isNumber(v)
	case strings.HasPrefix(name, "decimal"):
		_, isStr := v.(string)

		return isNumber(v) || isStr
	case name == "date" || strings.HasPrefix(name, "time"):
		_, isStr := v.(string)

		return isStr || isWholeNumber(v)
	}

	_, isStr := v.(string)

	return isStr
}

func validateRows(cols []rowColumn, rows []map[string]any) error {
	byName := make(map[string]rowColumn, len(cols))
	for _, c := range cols {
		byName[c.name] = c
	}

	for i, row := range rows {
		for k, v := range row {
			c, ok := byName[k]
			if !ok {
				return fmt.Errorf("%w: row %d: column %q does not exist in the table schema", ErrInvalidRows, i+1, k)
			}

			if v != nil && !valueMatchesType(c.typ, v) {
				return fmt.Errorf("%w: row %d: value of column %q is not of type %v", ErrInvalidRows, i+1, k, c.typ)
			}
		}

		for _, c := range cols {
			if v, ok := row[c.name]; c.required && (!ok || v == nil) {
				return fmt.Errorf("%w: row %d: required column %q is missing", ErrInvalidRows, i+1, c.name)
			}
		}
	}

	return nil
}

func validChannel(id string) bool { return id == "" || id == defaultChannelID }

// PutRows validates the payload against the table schema and buffers its rows on the table channel.
func (b *InMemoryBackend) PutRows(tableArn, channelID, format string, payload []byte) (int64, error) {
	if !validChannel(channelID) {
		return 0, fmt.Errorf("%w: only the default channel is supported", ErrInvalidRows)
	}

	if len(payload) > maxPutRowsBytes {
		return 0, fmt.Errorf("%w: payload exceeds %d bytes", ErrInvalidRows, maxPutRowsBytes)
	}

	b.muTables.RLock("PutRows")
	defer b.muTables.RUnlock()

	b.muState.Lock("PutRows")
	defer b.muState.Unlock()

	t, ok := b.tables.Get(tableArn)
	if !ok {
		return 0, fmt.Errorf("%w: table %q not found", ErrTableNotFound, tableArn)
	}

	cols, err := tableColumns(t)
	if err != nil {
		return 0, err
	}

	rows, err := decodeRows(format, payload)
	if err != nil {
		return 0, err
	}

	if len(rows) == 0 || len(rows) > maxPutRowsRows {
		return 0, fmt.Errorf("%w: a request must carry between 1 and %d rows", ErrInvalidRows, maxPutRowsRows)
	}

	if err = validateRows(cols, rows); err != nil {
		return 0, err
	}

	ch, ok := b.tableChannels.Get(tableArn)
	if !ok {
		ch = &TableChannel{TableARN: tableArn}
	}

	n := int64(len(rows))
	ch.BufferedRows += n
	ch.AcceptedRows += n
	b.tableChannels.Put(ch)

	return n, nil
}

// GetChannel returns the state of a table's PutRows channel.
func (b *InMemoryBackend) GetChannel(tableArn, channelID string) (ChannelInfo, error) {
	b.muTables.RLock("GetChannel")
	defer b.muTables.RUnlock()

	b.muState.RLock("GetChannel")
	defer b.muState.RUnlock()

	if !b.tables.Has(tableArn) {
		return ChannelInfo{}, fmt.Errorf("%w: table %q not found", ErrTableNotFound, tableArn)
	}

	if !validChannel(channelID) {
		return ChannelInfo{}, fmt.Errorf("%w: channel %q not found", ErrTableNotFound, channelID)
	}

	info := ChannelInfo{State: channelStateAct}
	if ch, ok := b.tableChannels.Get(tableArn); ok {
		info.BufferedRows = ch.BufferedRows
	}

	return info, nil
}
