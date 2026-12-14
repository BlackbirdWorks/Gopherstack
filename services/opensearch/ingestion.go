package opensearch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

func (b *InMemoryBackend) ingestionScopeARN(scope, scopeID, kind, id string) string {
	if scope == ingestScopeCollection {
		return arn.Build("aoss", b.region, b.accountID, fmt.Sprintf("collection/%s/%s/%s", scopeID, kind, id))
	}

	return arn.Build("es", b.region, b.accountID, fmt.Sprintf("domain/%s/%s/%s", scopeID, kind, id))
}

func (b *InMemoryBackend) ingestionScopeExistsLocked(scope, scopeID string) error {
	_, err := b.ingestionScopeARNLocked(scope, scopeID)

	return err
}

func (b *InMemoryBackend) ingestionScopeARNLocked(scope, scopeID string) (string, error) {
	if scope == ingestScopeCollection {
		if _, ok := b.serverlessCollectionByIDLocked(scopeID); !ok {
			return "", opNotFound("Collection %s not found", scopeID)
		}

		return "", nil
	}

	d, err := b.liveDomainLocked(scopeID)
	if err != nil {
		return "", err
	}

	return d.ARN, nil
}

func validateIngestionTags(tags map[string]string) error {
	if len(tags) > maxIngestionTags {
		return opValidation("a resource can have at most %d tags", maxIngestionTags)
	}

	return nil
}

func validateIngestionJobSpec(spec *IngestionSpec) error {
	switch {
	case spec.ScopeID == "":
		return opValidation("the domain or collection identifier is required")
	case spec.Name == "":
		return opValidation("The ingestion job name is required")
	case spec.IndexName == "":
		return opValidation("IndexName is required")
	case spec.Bucket == "":
		return opValidation("The S3 source bucket is required")
	}

	return validateIngestionTags(spec.Tags)
}

func (b *InMemoryBackend) validateStreamSpec(scope string, spec *IngestionSpec) error {
	switch {
	case spec.ScopeID == "":
		return opValidation("the domain or collection identifier is required")
	case spec.Name == "":
		return opValidation("The ingestion stream name is required")
	case spec.IndexName == "":
		return opValidation("IndexName is required")
	case spec.RoleARN == "":
		return opValidation("RoleArn is required")
	case spec.SqsARN == "":
		return opValidation("The SQS queue ARN is required")
	case len(spec.Buckets) > maxStreamBuckets:
		return opValidation("a stream can read from at most %d buckets", maxStreamBuckets)
	}

	if acct := arnAccount(spec.RoleARN); acct == "" || acct != b.accountID {
		return opValidation("RoleArn must be an IAM role in the same account as the %s", scope)
	}

	for _, bk := range spec.Buckets {
		if bk.Bucket == "" {
			return opValidation("every stream bucket needs a Bucket")
		}

		if bk.InitialScan != "" && bk.InitialScan != ingestScanEnabled && bk.InitialScan != ingestScanDisabled {
			return opValidation("InitialScan must be ENABLED or DISABLED")
		}
	}

	return validateIngestionTags(spec.Tags)
}

// ingestObjects reads every object under prefix and indexes its JSON documents.
func (b *InMemoryBackend) ingestObjects(
	ctx context.Context, scope, scopeID, index, failureIndex, bucket, prefix string,
) (IngestionStats, []IngestionIssue) {
	keys, err := b.listS3Keys(ctx, bucket, prefix)

	switch {
	case errors.Is(err, errS3NotWired):
		logger.Load(ctx).InfoContext(ctx, "opensearch ingestion: S3 not wired, would read objects",
			"bucket", bucket, "prefix", prefix)

		return IngestionStats{}, nil
	case err != nil:
		return IngestionStats{}, []IngestionIssue{{
			Code: ingestIssueSrcMissing, Message: fmt.Sprintf("The S3 bucket %s was not found.", bucket),
		}}
	}

	slices.Sort(keys)

	stats := IngestionStats{Discovered: int64(len(keys))}

	for _, key := range keys {
		if b.ingestObject(ctx, scope, scopeID, index, failureIndex, bucket, key) {
			stats.Ingested++
		} else {
			stats.Failed++
		}
	}

	return stats, nil
}

func (b *InMemoryBackend) ingestObject(
	ctx context.Context, scope, scopeID, index, failureIndex, bucket, key string,
) bool {
	body, err := b.readS3Object(ctx, bucket, key)
	if err == nil {
		var docs []map[string]any

		if docs, err = parseDocuments(body); err == nil {
			err = b.storeIngestedDocs(scope, scopeID, index, docs)
		}
	}

	if err == nil {
		return true
	}

	if failureIndex != "" && scope == ingestScopeDomain {
		_ = b.storeIngestedDocs(scope, scopeID, failureIndex, []map[string]any{
			{ingestionFailureKey: key, "bucket": bucket, "reason": err.Error()},
		})
	}

	return false
}

// storeIngestedDocs indexes docs into a domain index (creating it); collections hold no document store.
func (b *InMemoryBackend) storeIngestedDocs(scope, scopeID, index string, docs []map[string]any) error {
	if scope == ingestScopeCollection {
		return nil
	}

	if _, err := b.GetIndex(scopeID, index); err != nil {
		if _, createErr := b.CreateIndex(scopeID, index, nil, nil, nil, nil); createErr != nil {
			return createErr
		}
	}

	for _, doc := range docs {
		if _, _, _, err := b.IndexDocument(scopeID, index, "", doc); err != nil {
			return err
		}
	}

	return nil
}

func (b *InMemoryBackend) settleDeadline() time.Time {
	return b.clock().Add(b.processingDelay)
}

func jobViewOf(j *IngestionJob, now time.Time) IngestionJobView {
	cp := *j
	cp.FailureReasons = slices.Clone(j.FailureReasons)

	v := IngestionJobView{IngestionJob: cp, Status: j.FinalStatus, State: j.FinalState}

	if now.Before(j.SettleAt) {
		v.State = ingestStateStarting

		if j.FinalStatus == ingestJobCancelled {
			v.Status = ingestJobCancelling
		} else {
			v.Status = ingestJobCreating
		}
	}

	return v
}

// CreateIngestionJob runs a one-shot S3 ingestion and records the job.
func (b *InMemoryBackend) CreateIngestionJob(
	ctx context.Context, scope string, spec *IngestionSpec,
) (IngestionJobView, error) {
	if err := validateIngestionJobSpec(spec); err != nil {
		return IngestionJobView{}, err
	}

	b.mu.RLock("CreateIngestionJob")
	scopeARN, err := b.ingestionScopeARNLocked(scope, spec.ScopeID)

	if err == nil {
		if prior := b.jobByTokenLocked(scope, spec); prior != nil {
			v := jobViewOf(prior, b.clock())
			b.mu.RUnlock()

			return v, nil
		}

		err = b.ingestionJobNameFreeLocked(scope, spec.ScopeID, spec.Name)
	}

	b.mu.RUnlock()

	if err != nil {
		return IngestionJobView{}, err
	}

	stats, issues := b.ingestObjects(
		ctx, scope, spec.ScopeID, spec.IndexName, spec.FailureIndex, spec.Bucket, spec.KeyPrefix)

	b.mu.Lock("CreateIngestionJob")
	defer b.mu.Unlock()

	if err = b.ingestionJobNameFreeLocked(scope, spec.ScopeID, spec.Name); err != nil {
		return IngestionJobView{}, err
	}

	now := b.clock()
	id := awsid.New("ij-")
	j := &IngestionJob{
		ID: id, Name: spec.Name, Scope: scope, ScopeID: spec.ScopeID, ScopeARN: scopeARN, ClientToken: spec.ClientToken,
		ARN:       b.ingestionScopeARN(scope, spec.ScopeID, "ingestion-job", id),
		IndexName: spec.IndexName, FailureIndex: spec.FailureIndex, Bucket: spec.Bucket,
		BucketOwner: spec.BucketOwner, KeyPrefix: spec.KeyPrefix, Tags: spec.Tags,
		CreatedAt: now, UpdatedAt: now, SettleAt: b.settleDeadline(), Revision: 1,
		Stats: stats, FinalStatus: ingestJobCompleted, FinalState: ingestStateComplete,
	}

	if len(issues) > 0 {
		j.FinalStatus, j.FinalState, j.FailureReasons = ingestJobFailed, ingestStateFailed, issues
	}

	b.ingestionJobs.Put(j)

	return jobViewOf(j, now), nil
}

func (b *InMemoryBackend) ingestionJobNameFreeLocked(scope, scopeID, name string) error {
	for _, j := range b.ingestionJobs.All() {
		if j.Scope == scope && j.ScopeID == scopeID && j.Name == name {
			return opAlreadyExists(scope, "An ingestion job named %q already exists.", name)
		}
	}

	return nil
}

func (b *InMemoryBackend) ingestionJobLocked(scope, scopeID, id string) (*IngestionJob, error) {
	if err := b.ingestionScopeExistsLocked(scope, scopeID); err != nil {
		return nil, err
	}

	j, ok := b.ingestionJobs.Get(id)
	if !ok || j.Scope != scope || j.ScopeID != scopeID {
		return nil, opNotFound("Ingestion job %s not found", id)
	}

	return j, nil
}

// GetIngestionJob returns one job.
func (b *InMemoryBackend) GetIngestionJob(scope, scopeID, id string) (IngestionJobView, error) {
	b.mu.RLock("GetIngestionJob")
	defer b.mu.RUnlock()

	j, err := b.ingestionJobLocked(scope, scopeID, id)
	if err != nil {
		return IngestionJobView{}, err
	}

	return jobViewOf(j, b.clock()), nil
}

func validateIngestionPage(token string, maxResults *int32) (int, error) {
	if token != "" && page.ValidateToken(token) != nil {
		return 0, opValidation("Invalid pagination token")
	}

	if maxResults == nil {
		return 0, nil
	}

	if *maxResults < 1 || *maxResults > ingestionPageLimit {
		return 0, opValidation("maxResults must be between 1 and %d", ingestionPageLimit)
	}

	return int(*maxResults), nil
}

// ListIngestionJobs lists a scope's jobs sorted by ID.
func (b *InMemoryBackend) ListIngestionJobs(
	scope, scopeID, token string, maxResults *int32,
) ([]IngestionJobView, string, error) {
	limit, err := validateIngestionPage(token, maxResults)
	if err != nil {
		return nil, "", err
	}

	b.mu.RLock("ListIngestionJobs")

	if err = b.ingestionScopeExistsLocked(scope, scopeID); err != nil {
		b.mu.RUnlock()

		return nil, "", err
	}

	now := b.clock()
	views := []IngestionJobView{}

	for _, j := range b.ingestionJobs.All() {
		if j.Scope == scope && j.ScopeID == scopeID {
			views = append(views, jobViewOf(j, now))
		}
	}

	b.mu.RUnlock()

	slices.SortFunc(views, func(a, c IngestionJobView) int { return strings.Compare(a.ID, c.ID) })

	pg := page.New(views, token, limit, ingestionPageLimit)

	return pg.Data, pg.Next, nil
}

// CancelIngestionJob cancels a job that has not finished.
func (b *InMemoryBackend) CancelIngestionJob(scope, scopeID, id string) (IngestionJobView, error) {
	b.mu.Lock("CancelIngestionJob")
	defer b.mu.Unlock()

	j, err := b.ingestionJobLocked(scope, scopeID, id)
	if err != nil {
		return IngestionJobView{}, err
	}

	now := b.clock()
	if cur := jobViewOf(j, now); cur.Status != ingestJobCreating {
		return IngestionJobView{}, opConflict("Ingestion job %s is %s and can't be cancelled.", id, cur.Status)
	}

	j.FinalStatus, j.FinalState = ingestJobCancelled, ingestStateStopped
	j.SettleAt = b.settleDeadline()
	j.UpdatedAt = now
	j.Revision++

	return jobViewOf(j, now), nil
}

func streamViewOf(s *IngestionStream, now time.Time) IngestionStreamView {
	cp := *s
	cp.Alerts = slices.Clone(s.Alerts)
	cp.Buckets = slices.Clone(s.Buckets)

	v := IngestionStreamView{IngestionStream: cp, Status: ingestStreamActive, State: ingestStateComplete}

	switch {
	case s.Deleting && now.Before(s.SettleAt):
		v.Status, v.State = ingestStreamDeleting, ingestStateStopped
	case s.Deleting:
		v.Status, v.State = ingestStreamDeleted, ingestStateStopped
	case now.Before(s.SettleAt):
		v.Status, v.State = ingestStreamCreating, ingestStateStarting
	}

	return v
}

func (b *InMemoryBackend) purgeDeletedStreamsLocked(now time.Time) {
	for _, s := range b.ingestionStreams.All() {
		if s.Deleting && !now.Before(s.SettleAt) {
			b.ingestionStreams.Delete(s.ID)
		}
	}
}

func (b *InMemoryBackend) ingestionStreamNameFreeLocked(scope, scopeID, name string) error {
	for _, s := range b.ingestionStreams.All() {
		if s.Scope == scope && s.ScopeID == scopeID && s.Name == name {
			return opAlreadyExists(scope, "An ingestion stream named %q already exists.", name)
		}
	}

	return nil
}

// CreateIngestionStream registers a stream and scans buckets that request an initial scan.
func (b *InMemoryBackend) CreateIngestionStream(
	ctx context.Context, scope string, spec *IngestionSpec,
) (IngestionStreamView, error) {
	b.mu.RLock("CreateIngestionStream")
	err := b.validateStreamSpec(scope, spec)

	var scopeARN string

	if err == nil {
		scopeARN, err = b.ingestionScopeARNLocked(scope, spec.ScopeID)
	}

	if err == nil {
		if prior := b.streamByTokenLocked(scope, spec); prior != nil {
			v := streamViewOf(prior, b.clock())
			b.mu.RUnlock()

			return v, nil
		}

		err = b.ingestionStreamNameFreeLocked(scope, spec.ScopeID, spec.Name)
	}

	b.mu.RUnlock()

	if err != nil {
		return IngestionStreamView{}, err
	}

	var (
		total  IngestionStats
		alerts []IngestionIssue
	)

	for _, bk := range spec.Buckets {
		if bk.InitialScan != ingestScanEnabled {
			continue
		}

		stats, issues := b.ingestObjects(ctx, scope, spec.ScopeID, spec.IndexName, spec.FailureIndex, bk.Bucket, "")
		total.Discovered += stats.Discovered
		total.Ingested += stats.Ingested
		total.Failed += stats.Failed
		alerts = append(alerts, issues...)
	}

	b.mu.Lock("CreateIngestionStream")
	defer b.mu.Unlock()

	now := b.clock()
	b.purgeDeletedStreamsLocked(now)

	if err = b.ingestionStreamNameFreeLocked(scope, spec.ScopeID, spec.Name); err != nil {
		return IngestionStreamView{}, err
	}

	id := awsid.New("is-")
	s := &IngestionStream{
		ID: id, Name: spec.Name, Scope: scope, ScopeID: spec.ScopeID, ScopeARN: scopeARN, ClientToken: spec.ClientToken,
		ARN:       b.ingestionScopeARN(scope, spec.ScopeID, "ingestion-stream", id),
		IndexName: spec.IndexName, FailureIndex: spec.FailureIndex, RoleARN: spec.RoleARN, SqsARN: spec.SqsARN,
		Buckets: slices.Clone(spec.Buckets), Tags: spec.Tags, CreatedAt: now, UpdatedAt: now,
		SettleAt: b.settleDeadline(), Revision: 1, Stats: total, Alerts: alerts,
	}
	b.ingestionStreams.Put(s)

	return streamViewOf(s, now), nil
}

func (b *InMemoryBackend) ingestionStreamLocked(scope, scopeID, id string) (*IngestionStream, error) {
	if err := b.ingestionScopeExistsLocked(scope, scopeID); err != nil {
		return nil, err
	}

	s, ok := b.ingestionStreams.Get(id)
	if !ok || s.Scope != scope || s.ScopeID != scopeID || streamViewOf(s, b.clock()).Status == ingestStreamDeleted {
		return nil, opNotFound("Ingestion stream %s not found", id)
	}

	return s, nil
}

// GetIngestionStream returns one stream.
func (b *InMemoryBackend) GetIngestionStream(scope, scopeID, id string) (IngestionStreamView, error) {
	b.mu.RLock("GetIngestionStream")
	defer b.mu.RUnlock()

	s, err := b.ingestionStreamLocked(scope, scopeID, id)
	if err != nil {
		return IngestionStreamView{}, err
	}

	return streamViewOf(s, b.clock()), nil
}

// ListIngestionStreams lists a scope's live streams sorted by ID.
func (b *InMemoryBackend) ListIngestionStreams(
	scope, scopeID, token string, maxResults *int32,
) ([]IngestionStreamView, string, error) {
	limit, err := validateIngestionPage(token, maxResults)
	if err != nil {
		return nil, "", err
	}

	b.mu.RLock("ListIngestionStreams")

	if err = b.ingestionScopeExistsLocked(scope, scopeID); err != nil {
		b.mu.RUnlock()

		return nil, "", err
	}

	now := b.clock()
	views := []IngestionStreamView{}

	for _, s := range b.ingestionStreams.All() {
		if v := streamViewOf(s, now); s.Scope == scope && s.ScopeID == scopeID && v.Status != ingestStreamDeleted {
			views = append(views, v)
		}
	}

	b.mu.RUnlock()

	slices.SortFunc(views, func(a, c IngestionStreamView) int { return strings.Compare(a.ID, c.ID) })

	pg := page.New(views, token, limit, ingestionPageLimit)

	return pg.Data, pg.Next, nil
}

// DeleteIngestionStream deletes a stream; it reports DELETING until the lifecycle delay passes.
func (b *InMemoryBackend) DeleteIngestionStream(scope, scopeID, id string) (IngestionStreamView, error) {
	b.mu.Lock("DeleteIngestionStream")
	defer b.mu.Unlock()

	s, err := b.ingestionStreamLocked(scope, scopeID, id)
	if err != nil {
		return IngestionStreamView{}, err
	}

	now := b.clock()
	s.Deleting = true
	s.SettleAt = b.settleDeadline()
	s.UpdatedAt = now
	s.Revision++

	v := streamViewOf(s, now)
	if v.Status == ingestStreamDeleted {
		b.ingestionStreams.Delete(id)
	}

	return v, nil
}

func (b *InMemoryBackend) removeIngestionLocked(scope, scopeID string) {
	for _, j := range b.ingestionJobs.All() {
		if j.Scope == scope && j.ScopeID == scopeID {
			b.ingestionJobs.Delete(j.ID)
		}
	}

	for _, s := range b.ingestionStreams.All() {
		if s.Scope == scope && s.ScopeID == scopeID {
			b.ingestionStreams.Delete(s.ID)
		}
	}
}

func (b *InMemoryBackend) jobByTokenLocked(scope string, spec *IngestionSpec) *IngestionJob {
	if spec.ClientToken == "" {
		return nil
	}

	for _, j := range b.ingestionJobs.All() {
		if j.Scope == scope && j.ScopeID == spec.ScopeID && j.ClientToken == spec.ClientToken {
			return j
		}
	}

	return nil
}

func (b *InMemoryBackend) streamByTokenLocked(scope string, spec *IngestionSpec) *IngestionStream {
	if spec.ClientToken == "" {
		return nil
	}

	for _, s := range b.ingestionStreams.All() {
		if s.Scope == scope && s.ScopeID == spec.ScopeID && s.ClientToken == spec.ClientToken && !s.Deleting {
			return s
		}
	}

	return nil
}
