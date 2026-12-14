package opensearch

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/httputils"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

// wireKeys renders member names for the classic REST-JSON (PascalCase) or serverless JSON-RPC (lowerCamel) surface.
type wireKeys bool

const (
	classicKeys    wireKeys = false
	serverlessKeys wireKeys = true
)

func (w wireKeys) k(name string) string {
	if !bool(w) || name == "" {
		return name
	}

	r := []rune(name)
	r[0] = unicode.ToLower(r[0])

	return string(r)
}

func (w wireKeys) scopeKey() string {
	if w == serverlessKeys {
		return "collectionId"
	}

	return wireDomainName
}

func (w wireKeys) tagsKey() string {
	if w == serverlessKeys {
		return "tags"
	}

	return "TagList"
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)

	return m
}

func strOf(m map[string]any, key string) string {
	s, _ := m[key].(string)

	return s
}

func parseTags(w wireKeys, in map[string]any) map[string]string {
	raw, _ := in[w.tagsKey()].([]any)
	if len(raw) == 0 {
		return nil
	}

	out := make(map[string]string, len(raw))

	for _, e := range raw {
		if t := mapOf(e); t != nil {
			out[strOf(t, w.k("Key"))] = strOf(t, w.k("Value"))
		}
	}

	return out
}

func parseIngestionSpec(w wireKeys, scopeID string, in map[string]any, stream bool) *IngestionSpec {
	spec := &IngestionSpec{
		ScopeID: scopeID, IndexName: strOf(in, w.k("IndexName")),
		FailureIndex: strOf(in, w.k("FailureIndexName")), ClientToken: strOf(in, "clientToken"),
		Tags: parseTags(w, in),
	}

	s3 := mapOf(mapOf(in[w.k("Source")])[w.k("S3")])

	if !stream {
		spec.Name = strOf(in, w.k("IngestionJobName"))
		spec.Bucket = strOf(s3, w.k("Bucket"))
		spec.BucketOwner = strOf(s3, w.k("BucketOwnerAccountId"))
		spec.KeyPrefix = strOf(s3, w.k("KeyPrefix"))

		return spec
	}

	spec.Name = strOf(in, w.k("IngestionStreamName"))
	spec.RoleARN = strOf(in, w.k("RoleArn"))
	spec.SqsARN = strOf(s3, w.k("SqsArn"))

	buckets, _ := s3[w.k("Buckets")].([]any)
	for _, e := range buckets {
		bk := mapOf(e)
		spec.Buckets = append(spec.Buckets, StreamBucket{
			Bucket: strOf(bk, w.k("Bucket")), Owner: strOf(bk, w.k("BucketOwnerAccountId")),
			InitialScan: strOf(bk, w.k("InitialScan")),
		})
	}

	return spec
}

func issuesWire(w wireKeys, issues []IngestionIssue) []map[string]any {
	out := make([]map[string]any, 0, len(issues))
	for _, i := range issues {
		out = append(out, map[string]any{w.k("Code"): i.Code, w.k("Message"): i.Message})
	}

	return out
}

func statsWire(w wireKeys, s IngestionStats) map[string]any {
	return map[string]any{w.k("S3"): map[string]any{
		w.k("ObjectsDiscovered"): s.Discovered, w.k("ObjectsIngested"): s.Ingested, w.k("ObjectsFailed"): s.Failed,
	}}
}

func putScope(w wireKeys, out map[string]any, scopeID, scopeARN string) {
	out[w.scopeKey()] = scopeID

	if w == classicKeys {
		out["DomainArn"] = scopeARN
	}
}

func jobDetailWire(w wireKeys, v IngestionJobView) map[string]any {
	s3 := map[string]any{w.k("Bucket"): v.Bucket}
	if v.BucketOwner != "" {
		s3[w.k("BucketOwnerAccountId")] = v.BucketOwner
	}

	if v.KeyPrefix != "" {
		s3[w.k("KeyPrefix")] = v.KeyPrefix
	}

	out := map[string]any{
		w.k("IngestionJobId"): v.ID, w.k("Arn"): v.ARN, w.k("IngestionJobName"): v.Name,
		w.k("IndexName"): v.IndexName, w.k("Source"): map[string]any{w.k("S3"): s3},
		w.k("Status"): v.Status, w.k("State"): v.State, w.k("Statistics"): statsWire(w, v.Stats),
		w.k("CreatedAt"): awstime.Epoch(v.CreatedAt), w.k("UpdatedAt"): awstime.Epoch(v.UpdatedAt),
	}
	putScope(w, out, v.ScopeID, v.ScopeARN)

	if v.FailureIndex != "" {
		out[w.k("FailureIndexName")] = v.FailureIndex
	}

	if w == serverlessKeys {
		out["revision"] = v.Revision
	}

	if len(v.FailureReasons) > 0 {
		out[w.k("FailureReasons")] = issuesWire(w, v.FailureReasons)
	}

	return out
}

func jobSummaryWire(w wireKeys, v IngestionJobView) map[string]any {
	return map[string]any{
		w.k("IngestionJobId"): v.ID, w.k("Arn"): v.ARN, w.k("IngestionJobName"): v.Name,
		w.k("IndexName"): v.IndexName, w.k("Status"): v.Status,
		w.k("CreatedAt"): awstime.Epoch(v.CreatedAt), w.k("UpdatedAt"): awstime.Epoch(v.UpdatedAt),
	}
}

func streamDetailWire(w wireKeys, v IngestionStreamView) map[string]any {
	buckets := make([]map[string]any, 0, len(v.Buckets))

	for _, b := range v.Buckets {
		e := map[string]any{w.k("Bucket"): b.Bucket}
		if b.Owner != "" {
			e[w.k("BucketOwnerAccountId")] = b.Owner
		}

		if b.InitialScan != "" {
			e[w.k("InitialScan")] = b.InitialScan
		}

		buckets = append(buckets, e)
	}

	out := map[string]any{
		w.k("IngestionStreamId"): v.ID, w.k("Arn"): v.ARN, w.k("IngestionStreamName"): v.Name,
		w.k("IndexName"): v.IndexName, w.k("RoleArn"): v.RoleARN, w.k("Status"): v.Status, w.k("State"): v.State,
		w.k("Source"):     map[string]any{w.k("S3"): map[string]any{w.k("SqsArn"): v.SqsARN, w.k("Buckets"): buckets}},
		w.k("Statistics"): statsWire(w, v.Stats),
		w.k("CreatedAt"):  awstime.Epoch(v.CreatedAt), w.k("UpdatedAt"): awstime.Epoch(v.UpdatedAt),
	}
	putScope(w, out, v.ScopeID, v.ScopeARN)

	if v.FailureIndex != "" {
		out[w.k("FailureIndexName")] = v.FailureIndex
	}

	if w == serverlessKeys {
		out["revision"] = v.Revision
	}

	if len(v.Alerts) > 0 {
		out[w.k("ActiveAlerts")] = issuesWire(w, v.Alerts)
	}

	return out
}

func streamSummaryWire(w wireKeys, v IngestionStreamView) map[string]any {
	return map[string]any{
		w.k("IngestionStreamId"): v.ID, w.k("Arn"): v.ARN, w.k("IngestionStreamName"): v.Name,
		w.k("IndexName"): v.IndexName, w.k("Status"): v.Status,
		w.k("CreatedAt"): awstime.Epoch(v.CreatedAt), w.k("UpdatedAt"): awstime.Epoch(v.UpdatedAt),
	}
}

// ingestionOps is the shared op logic; each returns the wire body for its surface.
type ingestionOps struct {
	h     *Handler
	scope string
	keys  wireKeys
}

func (o ingestionOps) createJob(ctx context.Context, scopeID string, in map[string]any) (map[string]any, error) {
	v, err := o.h.Backend.CreateIngestionJob(ctx, o.scope, parseIngestionSpec(o.keys, scopeID, in, false))
	if err != nil {
		return nil, err
	}

	return map[string]any{o.keys.k("IngestionJobDetail"): jobDetailWire(o.keys, v)}, nil
}

func (o ingestionOps) getJob(scopeID, id string) (map[string]any, error) {
	v, err := o.h.Backend.GetIngestionJob(o.scope, scopeID, id)
	if err != nil {
		return nil, err
	}

	return map[string]any{o.keys.k("IngestionJobDetail"): jobDetailWire(o.keys, v)}, nil
}

func (o ingestionOps) listJobs(scopeID, token string, maxResults *int32) (map[string]any, error) {
	views, next, err := o.h.Backend.ListIngestionJobs(o.scope, scopeID, token, maxResults)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(views))
	for _, v := range views {
		items = append(items, jobSummaryWire(o.keys, v))
	}

	out := map[string]any{o.keys.k("IngestionJobSummaries"): items}
	if next != "" {
		out[o.keys.k("NextToken")] = next
	}

	return out, nil
}

func (o ingestionOps) cancelJob(scopeID, id string) (map[string]any, error) {
	v, err := o.h.Backend.CancelIngestionJob(o.scope, scopeID, id)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		o.keys.k("IngestionJobId"): v.ID, o.keys.scopeKey(): v.ScopeID,
		o.keys.k("IngestionJobName"): v.Name, o.keys.k("Status"): v.Status,
	}, nil
}

func (o ingestionOps) createStream(ctx context.Context, scopeID string, in map[string]any) (map[string]any, error) {
	v, err := o.h.Backend.CreateIngestionStream(ctx, o.scope, parseIngestionSpec(o.keys, scopeID, in, true))
	if err != nil {
		return nil, err
	}

	return map[string]any{o.keys.k("IngestionStreamDetail"): streamDetailWire(o.keys, v)}, nil
}

func (o ingestionOps) getStream(scopeID, id string) (map[string]any, error) {
	v, err := o.h.Backend.GetIngestionStream(o.scope, scopeID, id)
	if err != nil {
		return nil, err
	}

	return map[string]any{o.keys.k("IngestionStreamDetail"): streamDetailWire(o.keys, v)}, nil
}

func (o ingestionOps) listStreams(scopeID, token string, maxResults *int32) (map[string]any, error) {
	views, next, err := o.h.Backend.ListIngestionStreams(o.scope, scopeID, token, maxResults)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(views))
	for _, v := range views {
		items = append(items, streamSummaryWire(o.keys, v))
	}

	out := map[string]any{o.keys.k("IngestionStreamSummaries"): items}
	if next != "" {
		out[o.keys.k("NextToken")] = next
	}

	return out, nil
}

func (o ingestionOps) deleteStream(scopeID, id string) (map[string]any, error) {
	v, err := o.h.Backend.DeleteIngestionStream(o.scope, scopeID, id)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		o.keys.k("IngestionStreamId"): v.ID, o.keys.scopeKey(): v.ScopeID,
		o.keys.k("IngestionStreamName"): v.Name, o.keys.k("Status"): v.Status,
	}, nil
}

func (h *Handler) writeOpError(r *http.Request, w http.ResponseWriter, err error) {
	if oe, ok := errors.AsType[*opError](err); ok {
		h.writeError(r, w, oe.status, oe.code, oe.msg)

		return
	}

	h.writeError(r, w, http.StatusInternalServerError, "InternalFailure", err.Error())
}

func maxResultsOf(m map[string]any) *int32 {
	if n, ok := m["maxResults"].(float64); ok {
		v := int32(min(max(n, -1), maxResultsClamp))

		return &v
	}

	return nil
}

func queryMaxResults(r *http.Request) *int32 {
	raw := r.URL.Query().Get("maxResults")
	if raw == "" {
		return nil
	}

	n, err := strconv.Atoi(raw)
	if err != nil {
		bad := int32(-1)

		return &bad
	}

	v := int32(n) //nolint:gosec // validated by the backend range check

	return &v
}

func readJSONMap(r *http.Request) (map[string]any, error) {
	body, err := httputils.ReadBody(r)
	if err != nil {
		return nil, err
	}

	out := map[string]any{}

	if len(body) > 0 {
		if jsonErr := json.Unmarshal(body, &out, jsonx.V1()); jsonErr != nil {
			return nil, opValidation("Request body is not valid JSON")
		}
	}

	return out, nil
}

// dispatchIngestionReplicationRoutes serves the domain-scoped ingestion and replication REST routes.
func (h *Handler) dispatchIngestionReplicationRoutes(w http.ResponseWriter, r *http.Request, rest string) bool {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || len(parts) > maxRoutePartsWithAction || parts[0] == "" {
		return false
	}

	domain, kind := parts[0], parts[1]
	ops := ingestionOps{h: h, scope: ingestScopeDomain, keys: classicKeys}

	var call func() (map[string]any, error)

	switch kind {
	case "replication":
		return h.dispatchReplicationRoute(w, r, domain, parts[2:])
	case kindIngestionJob, "ingestionJobs":
		call = h.jobRoute(ops, r, domain, parts)
	case kindIngestionStream, "ingestionStreams":
		call = h.streamRoute(ops, r, domain, parts)
	}

	if call == nil {
		return false
	}

	out, err := call()
	if err != nil {
		h.writeOpError(r, w, err)

		return true
	}

	h.writeJSON(r, w, out)

	return true
}

func (h *Handler) jobRoute(
	ops ingestionOps, r *http.Request, domain string, parts []string,
) func() (map[string]any, error) {
	n, m := len(parts), r.Method

	switch {
	case parts[1] == kindIngestionJob && n == maxRoutePartsWithAction && parts[3] == "cancel" && m == http.MethodPost:
		return func() (map[string]any, error) { return ops.cancelJob(domain, parts[2]) }
	case parts[1] == kindIngestionJob && n == 2 && m == http.MethodPost:
		return func() (map[string]any, error) {
			return h.withBody(r, func(in map[string]any) (map[string]any, error) {
				return ops.createJob(r.Context(), domain, in)
			})
		}
	case parts[1] == kindIngestionJob && n == 3 && m == http.MethodGet:
		return func() (map[string]any, error) { return ops.getJob(domain, parts[2]) }
	case parts[1] == "ingestionJobs" && n == 2 && m == http.MethodGet:
		return func() (map[string]any, error) {
			return ops.listJobs(domain, r.URL.Query().Get("nextToken"), queryMaxResults(r))
		}
	}

	return nil
}

func (h *Handler) streamRoute(
	ops ingestionOps, r *http.Request, domain string, parts []string,
) func() (map[string]any, error) {
	n, m := len(parts), r.Method

	switch {
	case parts[1] == kindIngestionStream && n == 2 && m == http.MethodPost:
		return func() (map[string]any, error) {
			return h.withBody(r, func(in map[string]any) (map[string]any, error) {
				return ops.createStream(r.Context(), domain, in)
			})
		}
	case parts[1] == kindIngestionStream && n == 3 && m == http.MethodGet:
		return func() (map[string]any, error) { return ops.getStream(domain, parts[2]) }
	case parts[1] == kindIngestionStream && n == 3 && m == http.MethodDelete:
		return func() (map[string]any, error) { return ops.deleteStream(domain, parts[2]) }
	case parts[1] == "ingestionStreams" && n == 2 && m == http.MethodGet:
		return func() (map[string]any, error) {
			return ops.listStreams(domain, r.URL.Query().Get("nextToken"), queryMaxResults(r))
		}
	}

	return nil
}

func (h *Handler) withBody(
	r *http.Request, fn func(map[string]any) (map[string]any, error),
) (map[string]any, error) {
	in, err := readJSONMap(r)
	if err != nil {
		return nil, err
	}

	return fn(in)
}

func (h *Handler) serverlessIngestionOps() map[string]serverlessJSONRPCOpFunc {
	o := ingestionOps{h: h, scope: ingestScopeCollection, keys: serverlessKeys}
	ctx := context.Background()

	return map[string]serverlessJSONRPCOpFunc{
		opCreateIngestionJob: func(in map[string]any) (map[string]any, error) {
			return o.createJob(ctx, strOf(in, "collectionId"), in)
		},
		opGetIngestionJob: func(in map[string]any) (map[string]any, error) {
			return o.getJob(strOf(in, "collectionId"), strOf(in, "ingestionJobId"))
		},
		opListIngestionJobs: func(in map[string]any) (map[string]any, error) {
			return o.listJobs(strOf(in, "collectionId"), strOf(in, "nextToken"), maxResultsOf(in))
		},
		opCancelIngestionJob: func(in map[string]any) (map[string]any, error) {
			return o.cancelJob(strOf(in, "collectionId"), strOf(in, "ingestionJobId"))
		},
		opCreateIngestionStream: func(in map[string]any) (map[string]any, error) {
			return o.createStream(ctx, strOf(in, "collectionId"), in)
		},
		opGetIngestionStream: func(in map[string]any) (map[string]any, error) {
			return o.getStream(strOf(in, "collectionId"), strOf(in, "ingestionStreamId"))
		},
		opListIngestionStreams: func(in map[string]any) (map[string]any, error) {
			return o.listStreams(strOf(in, "collectionId"), strOf(in, "nextToken"), maxResultsOf(in))
		},
		opDeleteIngestionStream: func(in map[string]any) (map[string]any, error) {
			return o.deleteStream(strOf(in, "collectionId"), strOf(in, "ingestionStreamId"))
		},
	}
}
