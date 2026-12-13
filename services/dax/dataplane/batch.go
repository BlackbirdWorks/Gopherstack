package dataplane

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsddb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

const (
	// writePairFields is the number of CBOR objects per batch item: key + value.
	writePairFields = 2
	// batchGetTupleLen is the element count of a BatchGetItem response envelope:
	// [responsesMap, unprocessedKeysMap].
	batchGetTupleLen = 2
)

// handleBatchWriteItem decodes a BatchWriteItem request and delegates each
// put/delete to the backend. Request shape:
//
//	map{ table: array(2*n)[ keyBytes, nonKeyBlobOrNil, ... ] } , optionalParams
func (s *Server) handleBatchWriteItem(r *Reader, w *Writer) error {
	ctx, cancel := s.requestContext(r)
	defer cancel()

	numTables, err := r.ReadMapLengthMax(maxBatchTables)
	if err != nil {
		return s.writeDecodeError(w, err)
	}

	requestItems := make(map[string][]types.WriteRequest, capHint(numTables))

	for i := range numTables {
		table, ks, e := s.readBatchTableHeader(ctx, r)
		if e != nil {
			return s.writeBatchTableError(r, w, e, numTables-i)
		}

		writes, e := s.readWriteRequests(r, ks)
		if e != nil {
			return s.writeDecodeError(w, e)
		}

		requestItems[table] = writes
	}

	if _, err = readItemOptionalParams(r, nil); err != nil {
		return err
	}

	if _, err = s.backend.BatchWriteItem(ctx, &awsddb.BatchWriteItemInput{RequestItems: requestItems}); err != nil {
		return s.writeBackendError(w, err)
	}

	s.cacheBatchWrites(ctx, requestItems)

	return s.writeBatchWriteResponse(w)
}

// writeBatchTableError answers a failure reading one table of a batch. For a schema lookup failure
// it first consumes the failing table's value, the remaining tables and the params map.
func (s *Server) writeBatchTableError(r *Reader, w *Writer, err error, tablesLeft int) error {
	if !isLookupError(err) {
		return s.writeDecodeError(w, err)
	}

	const itemsPerTable = 2

	// The failing table's name is already read; its value and every later table (name, value) remain.
	for range 1 + (tablesLeft-1)*itemsPerTable {
		if sErr := r.skip(); sErr != nil {
			return sErr
		}
	}

	if pErr := drainRequest(r, 0); pErr != nil {
		return pErr
	}

	return s.writeBackendError(w, err)
}

func (s *Server) readBatchTableHeader(ctx context.Context, r *Reader) (string, keySchema, error) {
	table, err := r.ReadString()
	if err != nil {
		return "", nil, err
	}

	ks, err := s.schemaFor(ctx, table)
	if err != nil {
		return "", nil, err
	}

	return table, ks, nil
}

func (s *Server) readWriteRequests(r *Reader, ks keySchema) ([]types.WriteRequest, error) {
	numObjs, err := r.ReadArrayLengthMax(maxBatchWriteItems * writePairFields)
	if err != nil {
		return nil, err
	}

	count := numObjs / writePairFields
	writes := make([]types.WriteRequest, 0, capHint(count))

	for range count {
		key, e := decodeItemKey(r, ks)
		if e != nil {
			return nil, e
		}

		isNull, e := r.ReadNull()
		if e != nil {
			return nil, e
		}

		if isNull {
			writes = append(writes, types.WriteRequest{
				DeleteRequest: &types.DeleteRequest{Key: key},
			})

			continue
		}

		nonKey, e := s.readNonKeyAttributes(r)
		if e != nil {
			return nil, e
		}

		writes = append(writes, types.WriteRequest{
			PutRequest: &types.PutRequest{Item: mergeItem(key, nonKey)},
		})
	}

	return writes, nil
}

// writeBatchWriteResponse writes an all-processed BatchWriteItem response:
// empty UnprocessedItems map, empty ConsumedCapacity array, empty ICM map.
func (s *Server) writeBatchWriteResponse(w *Writer) error {
	if err := writeOK(w); err != nil {
		return err
	}

	if err := w.WriteMapHeader(0); err != nil { // unprocessed items
		return err
	}

	if err := w.WriteArrayHeader(0); err != nil { // consumed capacity
		return err
	}

	return w.WriteMapHeader(0) // item collection metrics
}

// handleBatchGetItem decodes a BatchGetItem request and delegates to the
// backend. Request shape:
//
//	map{ table: array(3)[ consistentRead(bool), projectionOrNil, array(keys) ] }
func (s *Server) handleBatchGetItem(r *Reader, w *Writer) error {
	ctx, cancel := s.requestContext(r)
	defer cancel()

	numTables, err := r.ReadMapLengthMax(maxBatchTables)
	if err != nil {
		return s.writeDecodeError(w, err)
	}

	requestItems := make(map[string]types.KeysAndAttributes, capHint(numTables))
	schemas := make(map[string]keySchema, capHint(numTables))
	projs := make(map[string]*projection, capHint(numTables))

	var projErr error

	for i := range numTables {
		table, ks, kaa, proj, e := s.readBatchGetTable(ctx, r)
		if pe, ok := errors.AsType[*projectionError](e); ok {
			projErr = pe

			continue
		}

		if e != nil {
			return s.writeBatchTableError(r, w, e, numTables-i)
		}

		requestItems[table] = kaa
		schemas[table] = ks
		projs[table] = proj
	}

	if _, err = readItemOptionalParams(r, nil); err != nil {
		return err
	}

	if projErr != nil {
		return s.writeDecodeError(w, projErr)
	}

	out, err := s.batchGet(ctx, requestItems, schemas)
	if err != nil {
		return s.writeBackendError(w, err)
	}

	return s.writeBatchGetResponse(w, out, schemas, projs)
}

func (s *Server) readBatchGetTable(
	ctx context.Context, r *Reader,
) (string, keySchema, types.KeysAndAttributes, *projection, error) {
	var none types.KeysAndAttributes

	table, err := r.ReadString()
	if err != nil {
		return "", nil, none, nil, err
	}

	ks, err := s.schemaFor(ctx, table)
	if err != nil {
		return "", nil, none, nil, err
	}

	if _, err = r.ReadArrayLength(); err != nil { // always 3
		return "", nil, none, nil, err
	}

	consistent, err := r.readBoolOrInt()
	if err != nil {
		return "", nil, none, nil, err
	}

	proj, projErr := readOptionalProjection(r)
	if _, deferred := errors.AsType[*projectionError](projErr); projErr != nil && !deferred {
		return "", nil, none, nil, projErr
	}

	keys, err := s.readKeyList(r, ks)
	if err != nil {
		return "", nil, none, nil, err
	}

	if projErr != nil {
		return "", nil, none, nil, projErr
	}

	kaa := types.KeysAndAttributes{Keys: keys}
	if consistent {
		kaa.ConsistentRead = &consistent
	}

	return table, ks, kaa, proj, nil
}

// projectionError is a projection blob that failed to decode after the whole table entry was consumed.
type projectionError struct{ err error }

func (e *projectionError) Error() string { return e.err.Error() }

func (e *projectionError) Unwrap() error { return e.err }

// readOptionalProjection reads a per-table projection blob (bytes) or null.
// The backend is always asked for full items so the item cache stays full-fidelity;
// the projection only shapes the response.
func readOptionalProjection(r *Reader) (*projection, error) {
	isNull, err := r.ReadNull()
	if err != nil || isNull {
		return nil, err
	}

	blob, err := r.ReadBytes()
	if err != nil {
		return nil, err
	}

	proj, err := newDecodedExpression().decodeProjectionBlob(blob)
	if err != nil {
		return nil, &projectionError{err: err}
	}

	return proj, nil
}

func (s *Server) readKeyList(r *Reader, ks keySchema) ([]map[string]types.AttributeValue, error) {
	numKeys, err := r.ReadArrayLengthMax(maxBatchGetKeys)
	if err != nil {
		return nil, err
	}

	keys := make([]map[string]types.AttributeValue, 0, capHint(numKeys))

	for range numKeys {
		k, e := decodeItemKey(r, ks)
		if e != nil {
			return nil, e
		}

		keys = append(keys, k)
	}

	return keys, nil
}

// writeBatchGetResponse writes a BatchGetItem response:
// [ map{table: array(2*n)[keyBytes, nonKeyBlob,...]}, emptyUnprocessedMap ] then CC array.
func (s *Server) writeBatchGetResponse(
	w *Writer, out *awsddb.BatchGetItemOutput, schemas map[string]keySchema, projs map[string]*projection,
) error {
	if err := writeOK(w); err != nil {
		return err
	}

	if err := w.WriteArrayHeader(batchGetTupleLen); err != nil {
		return err
	}

	if err := w.WriteMapHeader(len(out.Responses)); err != nil {
		return err
	}

	for table, items := range out.Responses {
		if err := w.WriteString(table); err != nil {
			return err
		}

		if err := s.writeBatchGetTable(w, items, schemas[table], projs[table]); err != nil {
			return err
		}
	}

	if err := w.WriteMapHeader(0); err != nil { // unprocessed keys
		return err
	}

	return w.WriteArrayHeader(0) // consumed capacity
}

func (s *Server) writeBatchGetTable(
	w *Writer, items []map[string]types.AttributeValue, ks keySchema, proj *projection,
) error {
	if proj.hasProjection() {
		return writeProjectedItems(w, items, proj)
	}

	if err := w.WriteArrayHeader(len(items) * writePairFields); err != nil {
		return err
	}

	for _, item := range items {
		if err := encodeItemKey(w, item, ks); err != nil {
			return err
		}

		if err := s.writeNonKeyAttributes(w, item, ks); err != nil {
			return err
		}
	}

	return nil
}

func writeProjectedItems(w *Writer, items []map[string]types.AttributeValue, proj *projection) error {
	if err := w.WriteArrayHeader(len(items)); err != nil {
		return err
	}

	for _, item := range items {
		if err := writeProjectionMap(w, projectedEntries(item, proj.ordinals)); err != nil {
			return err
		}
	}

	return nil
}

// cacheBatchWrites writes a completed BatchWriteItem through to the item cache.
func (s *Server) cacheBatchWrites(ctx context.Context, requestItems map[string][]types.WriteRequest) {
	if s.cacheTTL() <= 0 {
		return
	}

	for table, writes := range requestItems {
		ks, id, err := s.describe(ctx, table)
		if err != nil {
			continue
		}

		for _, wreq := range writes {
			if wreq.PutRequest != nil {
				s.cachePut(table, id, ks, wreq.PutRequest.Item)
			} else if wreq.DeleteRequest != nil {
				s.cacheDeleted(table, id, wreq.DeleteRequest.Key)
			}
		}
	}
}

// batchGetPlan splits a BatchGetItem request into cache hits and keys still to fetch.
type batchGetPlan struct {
	hits     map[string][]map[string]types.AttributeValue
	misses   map[string]types.KeysAndAttributes
	tableIDs map[string]string
	anyHit   bool
}

func (s *Server) planBatchGet(
	ctx context.Context, req map[string]types.KeysAndAttributes, ttl time.Duration,
) (*batchGetPlan, error) {
	p := &batchGetPlan{
		hits:     make(map[string][]map[string]types.AttributeValue, len(req)),
		misses:   make(map[string]types.KeysAndAttributes, len(req)),
		tableIDs: make(map[string]string, len(req)),
	}

	for table, kaa := range req {
		if aws.ToBool(kaa.ConsistentRead) {
			p.misses[table] = kaa

			continue
		}

		_, id, err := s.describe(ctx, table)
		if err != nil {
			return nil, err
		}

		p.tableIDs[table] = id
		p.hits[table] = nil

		var missed []map[string]types.AttributeValue

		for _, key := range kaa.Keys {
			item, hit := s.itemCache.get(s.cacheKey(table, key), id, ttl)
			switch {
			case !hit:
				missed = append(missed, key)
			case item != nil:
				p.anyHit = true
				p.hits[table] = append(p.hits[table], item)
			default:
				p.anyHit = true
			}
		}

		if len(missed) > 0 {
			kaa.Keys = missed
			p.misses[table] = kaa
		}
	}

	return p, nil
}

// batchGet serves each key of an eventually consistent read from the item cache when it can and
// fills the cache (missing keys as negative entries) from the backend for the rest.
func (s *Server) batchGet(
	ctx context.Context, req map[string]types.KeysAndAttributes, schemas map[string]keySchema,
) (*awsddb.BatchGetItemOutput, error) {
	ttl := s.cacheTTL()
	if ttl <= 0 {
		return s.backend.BatchGetItem(ctx, &awsddb.BatchGetItemInput{RequestItems: req})
	}

	p, err := s.planBatchGet(ctx, req, ttl)
	if err != nil {
		return nil, err
	}

	if p.anyHit {
		if err = authorizeAction(ctx, s.authorizer() != nil, actionBatchGetItem); err != nil {
			return nil, err
		}
	}

	out := &awsddb.BatchGetItemOutput{}

	if len(p.misses) > 0 {
		fetched, fErr := s.backend.BatchGetItem(ctx, &awsddb.BatchGetItemInput{RequestItems: p.misses})
		if fErr != nil {
			return nil, fErr
		}

		out = fetched

		if len(fetched.UnprocessedKeys) == 0 {
			s.fillBatchGet(p.misses, p.tableIDs, schemas, fetched.Responses)
		}
	}

	if out.Responses == nil {
		out.Responses = make(map[string][]map[string]types.AttributeValue, len(p.hits))
	}

	for table, items := range p.hits {
		out.Responses[table] = append(out.Responses[table], items...)
	}

	return out, nil
}

func (s *Server) fillBatchGet(
	misses map[string]types.KeysAndAttributes,
	tableIDs map[string]string,
	schemas map[string]keySchema,
	responses map[string][]map[string]types.AttributeValue,
) {
	for table, kaa := range misses {
		id, cacheable := tableIDs[table]
		if !cacheable {
			continue
		}

		found := make(map[string]map[string]types.AttributeValue, len(responses[table]))
		for _, item := range responses[table] {
			found[s.cacheKey(table, keyOf(item, schemas[table]))] = item
		}

		for _, key := range kaa.Keys {
			ckey := s.cacheKey(table, key)
			s.itemCache.put(ckey, id, found[ckey])
		}
	}
}
