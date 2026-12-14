package mgn

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	resourceRemoteSourceAction = "REMOTE_SOURCE_ACTION"
	resourceRSAJob             = "REMOTE_SOURCE_ACTION_JOB"

	rsaJobPending   = "PENDING"
	rsaJobRunning   = "RUNNING"
	rsaJobCompleted = "COMPLETED"

	rsaInvPending    = "PENDING"
	rsaInvInProgress = "IN_PROGRESS"
	rsaInvSuccess    = "SUCCESS"

	rsaOSAll = "all"
)

func rsaOperatingSystems() []string { return []string{"linux", "windows", rsaOSAll} }

func rsaInvStatuses() []string {
	return []string{
		"PENDING", "IN_PROGRESS", "DELAYED", "SUCCESS", "CANCELLED", "TIMED_OUT", "FAILED", "CANCELLING", "STALLED",
	}
}

// RemoteSourceAction mirrors types.RemoteSourceAction.
type RemoteSourceAction struct {
	Tags             *tags.Tags `json:"tags,omitempty"`
	TimeoutSeconds   *int32     `json:"timeoutSeconds,omitempty"`
	ID               string     `json:"id"`
	Arn              string     `json:"arn"`
	Name             string     `json:"name"`
	Description      string     `json:"description,omitempty"`
	OperatingSystem  string     `json:"operatingSystem,omitempty"`
	SsmParameterName string     `json:"ssmParameterName"`
}

// RemoteSourceActionJob mirrors types.RemoteSourceActionJob.
type RemoteSourceActionJob struct {
	CreatedAt    time.Time  `json:"createdAt"`
	StartedAt    time.Time  `json:"startedAt"`
	EndedAt      time.Time  `json:"endedAt"`
	Tags         *tags.Tags `json:"tags,omitempty"`
	ID           string     `json:"id"`
	Arn          string     `json:"arn"`
	ConnectorArn string     `json:"connectorArn"`
	Status       string     `json:"status"`
	StatusReason string     `json:"statusReason,omitempty"`
	ClientToken  string     `json:"clientToken,omitempty"`
	ActionArns   []string   `json:"actionArns"`
	ServerArns   []string   `json:"serverArns"`
}

// RemoteSourceActionInvocation mirrors types.RemoteSourceActionInvocation.
type RemoteSourceActionInvocation struct {
	CreatedAt    time.Time `json:"createdAt"`
	StartedAt    time.Time `json:"startedAt"`
	EndedAt      time.Time `json:"endedAt"`
	JobID        string    `json:"jobId"`
	ActionArn    string    `json:"actionArn"`
	ServerArn    string    `json:"serverArn"`
	SsmCommandID string    `json:"ssmCommandId"`
	Status       string    `json:"status"`
}

// RemoteSourceActionInvocationResult mirrors types.RemoteSourceActionInvocationResult.
type RemoteSourceActionInvocationResult struct {
	StartedAt               time.Time
	EndedAt                 time.Time
	ConnectorOwnerAccountID string
	RemoteSourceActionID    string
	Status                  string
}

func remoteSourceActionKeyFn(v *RemoteSourceAction) string { return v.ID }

func rsaJobKeyFn(v *RemoteSourceActionJob) string { return v.ID }

func rsaInvocationKey(jobID, actionArn, serverArn string) string {
	return jobID + "#" + actionArn + "#" + serverArn
}

func rsaInvocationKeyFn(v *RemoteSourceActionInvocation) string {
	return rsaInvocationKey(v.JobID, v.ActionArn, v.ServerArn)
}

func rsaInvocationByJobIndexKeyFn(v *RemoteSourceActionInvocation) string { return v.JobID }

func (b *InMemoryBackend) remoteSourceActionARN(id string) string {
	return arn.Build("mgn", b.region, b.accountID, "remote-source-action/"+id)
}

func (b *InMemoryBackend) rsaJobARN(id string) string {
	return arn.Build("mgn", b.region, b.accountID, "remote-source-action-job/"+id)
}

func (a *RemoteSourceAction) clone() *RemoteSourceAction {
	cp := *a

	if a.TimeoutSeconds != nil {
		v := *a.TimeoutSeconds
		cp.TimeoutSeconds = &v
	}

	return &cp
}

func (j *RemoteSourceActionJob) clone() *RemoteSourceActionJob {
	cp := *j
	cp.ActionArns = slices.Clone(j.ActionArns)
	cp.ServerArns = slices.Clone(j.ServerArns)

	return &cp
}

// checkAccount rejects a request that addresses another account; this backend serves one account.
func (b *InMemoryBackend) checkAccount(accountID string) error {
	if accountID != "" && accountID != b.accountID {
		return &apiError{cause: errAccessDenied, message: "account " + accountID + " is not accessible"}
	}

	return nil
}

func normalizeRSAOperatingSystem(os string) (string, error) {
	if os == "" {
		return "", nil
	}

	if !slices.Contains(rsaOperatingSystems(), os) {
		return "", validationError("operatingSystem must be one of linux, windows or all")
	}

	if os == rsaOSAll {
		return "", nil
	}

	return os, nil
}

func validateRSATimeout(t *int32) error {
	if t != nil && *t <= 0 {
		return validationError("timeoutSeconds must be positive")
	}

	return nil
}

// CreateRemoteSourceActionInput carries CreateRemoteSourceAction's members.
type CreateRemoteSourceActionInput struct {
	TimeoutSeconds   *int32
	Tags             map[string]string
	AccountID        string
	Name             string
	SsmParameterName string
	Description      string
	OperatingSystem  string
}

// CreateRemoteSourceAction registers a script, held in an SSM parameter, to run on source servers.
func (b *InMemoryBackend) CreateRemoteSourceAction(in CreateRemoteSourceActionInput) (*RemoteSourceAction, error) {
	if err := b.checkAccount(in.AccountID); err != nil {
		return nil, err
	}

	if in.Name == "" || in.SsmParameterName == "" {
		return nil, validationError("name and ssmParameterName are required")
	}

	os, err := normalizeRSAOperatingSystem(in.OperatingSystem)
	if err != nil {
		return nil, err
	}

	if err = validateRSATimeout(in.TimeoutSeconds); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateRemoteSourceAction")
	defer b.mu.Unlock()

	id := awsid.New("rsa-")
	t := tags.New("mgn.remotesourceaction." + id + ".tags")
	t.Merge(in.Tags)

	a := &RemoteSourceAction{
		ID: id, Arn: b.remoteSourceActionARN(id), Name: in.Name, Description: in.Description,
		OperatingSystem: os, SsmParameterName: in.SsmParameterName, TimeoutSeconds: in.TimeoutSeconds, Tags: t,
	}
	b.remoteSourceActions.Put(a)

	return a.clone(), nil
}

// UpdateRemoteSourceActionInput carries UpdateRemoteSourceAction's members; nil pointers are left unchanged.
type UpdateRemoteSourceActionInput struct {
	Name             *string
	Description      *string
	OperatingSystem  *string
	SsmParameterName *string
	TimeoutSeconds   *int32
	AccountID        string
	ID               string
}

// UpdateRemoteSourceAction applies a partial update.
func (b *InMemoryBackend) UpdateRemoteSourceAction(in UpdateRemoteSourceActionInput) (*RemoteSourceAction, error) {
	if err := b.checkAccount(in.AccountID); err != nil {
		return nil, err
	}

	if (in.Name != nil && *in.Name == "") || (in.SsmParameterName != nil && *in.SsmParameterName == "") {
		return nil, validationError("name and ssmParameterName must not be empty")
	}

	if err := validateRSATimeout(in.TimeoutSeconds); err != nil {
		return nil, err
	}

	var os string

	if in.OperatingSystem != nil {
		var err error

		if os, err = normalizeRSAOperatingSystem(*in.OperatingSystem); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("UpdateRemoteSourceAction")
	defer b.mu.Unlock()

	a, ok := b.remoteSourceActions.Get(in.ID)
	if !ok {
		return nil, notFoundError(resourceRemoteSourceAction, in.ID)
	}

	if in.Name != nil {
		a.Name = *in.Name
	}

	if in.Description != nil {
		a.Description = *in.Description
	}

	if in.OperatingSystem != nil {
		a.OperatingSystem = os
	}

	if in.SsmParameterName != nil {
		a.SsmParameterName = *in.SsmParameterName
	}

	if in.TimeoutSeconds != nil {
		a.TimeoutSeconds = in.TimeoutSeconds
	}

	return a.clone(), nil
}

// DeleteRemoteSourceAction deletes an action no unfinished job still references.
func (b *InMemoryBackend) DeleteRemoteSourceAction(accountID, id string) error {
	if err := b.checkAccount(accountID); err != nil {
		return err
	}

	b.mu.Lock("DeleteRemoteSourceAction")
	defer b.mu.Unlock()

	a, ok := b.remoteSourceActions.Get(id)
	if !ok {
		return notFoundError(resourceRemoteSourceAction, id)
	}

	for _, j := range b.rsaJobs.All() {
		if j.Status != rsaJobCompleted && slices.Contains(j.ActionArns, a.Arn) {
			return conflictErrorWithResource(resourceRemoteSourceAction, id,
				"remote source action "+id+" is used by running job "+j.ID)
		}
	}

	closeTags(a.Tags)
	b.remoteSourceActions.Delete(id)

	return nil
}

// ListRemoteSourceActions returns a page of actions, optionally restricted to ids.
func (b *InMemoryBackend) ListRemoteSourceActions(
	accountID string, ids []string, token string, limit int,
) (page.Page[*RemoteSourceAction], error) {
	if err := b.checkAccount(accountID); err != nil {
		return page.Page[*RemoteSourceAction]{}, err
	}

	b.mu.RLock("ListRemoteSourceActions")
	defer b.mu.RUnlock()

	all := b.remoteSourceActions.Snapshot()
	out := make([]*RemoteSourceAction, 0, len(all))

	for _, a := range all {
		if len(ids) == 0 || slices.Contains(ids, a.ID) {
			out = append(out, a.clone())
		}
	}

	return page.New(out, token, limit, defaultPageLimit), nil
}

// StartRemoteSourceActionJobInput carries StartRemoteSourceActionJob's members.
type StartRemoteSourceActionJobInput struct {
	Tags         map[string]string
	AccountID    string
	ConnectorArn string
	ClientToken  string
	ActionArns   []string
	ServerArns   []string
}

func (b *InMemoryBackend) validateRSAJobTargetsLocked(in StartRemoteSourceActionJobInput) error {
	connID, ok := resourceIDFromARN(in.ConnectorArn, ":connector/")
	if !ok {
		return validationError("connectorArn is not a connector ARN")
	}

	if _, found := b.connectors.Get(connID); !found {
		return notFoundError(resourceConnector, in.ConnectorArn)
	}

	for _, a := range in.ActionArns {
		id, isARN := resourceIDFromARN(a, ":remote-source-action/")
		if !isARN {
			return validationError("remoteSourceActionArns must hold remote source action ARNs")
		}

		if _, found := b.remoteSourceActions.Get(id); !found {
			return notFoundError(resourceRemoteSourceAction, a)
		}
	}

	for _, s := range in.ServerArns {
		id, isARN := resourceIDFromARN(s, ":source-server/")
		if !isARN {
			return validationError("sourceServerArns must hold source server ARNs")
		}

		if _, found := b.sourceServers.Get(id); !found {
			return notFoundError(resourceSourceServer, s)
		}
	}

	return nil
}

// StartRemoteSourceActionJob runs actions on source servers through a connector. The SSM command is
// not sent to a connector: each invocation progresses on a timer and logs what would run.
func (b *InMemoryBackend) StartRemoteSourceActionJob(
	in StartRemoteSourceActionJobInput,
) (*RemoteSourceActionJob, error) {
	if err := b.checkAccount(in.AccountID); err != nil {
		return nil, err
	}

	if in.ConnectorArn == "" || len(in.ActionArns) == 0 || len(in.ServerArns) == 0 {
		return nil, validationError("connectorArn, remoteSourceActionArns and sourceServerArns are required")
	}

	b.mu.Lock("StartRemoteSourceActionJob")
	defer b.mu.Unlock()

	if in.ClientToken != "" {
		for _, j := range b.rsaJobs.All() {
			if j.ClientToken == in.ClientToken {
				return j.clone(), nil
			}
		}
	}

	if err := b.validateRSAJobTargetsLocked(in); err != nil {
		return nil, err
	}

	id := awsid.New("rsajob-")
	t := tags.New("mgn.remotesourceactionjob." + id + ".tags")
	t.Merge(in.Tags)

	j := &RemoteSourceActionJob{
		ID: id, Arn: b.rsaJobARN(id), ConnectorArn: in.ConnectorArn, Status: rsaJobPending,
		ClientToken: in.ClientToken, ActionArns: slices.Clone(in.ActionArns), ServerArns: slices.Clone(in.ServerArns),
		CreatedAt: time.Now().UTC(), Tags: t,
	}
	b.rsaJobs.Put(j)

	for _, a := range j.ActionArns {
		for _, s := range j.ServerArns {
			b.rsaInvocations.Put(&RemoteSourceActionInvocation{
				JobID: id, ActionArn: a, ServerArn: s, SsmCommandID: uuid.NewString(),
				Status: rsaInvPending, CreatedAt: j.CreatedAt,
			})
		}
	}

	b.scheduleRSAJobLocked(id)

	return j.clone(), nil
}

func (b *InMemoryBackend) scheduleRSAJobLocked(jobID string) {
	b.work.After("RemoteSourceActionJobStarted", b.transitionDelay(), func() {
		b.tickRSAJob(jobID, rsaJobPending, rsaJobRunning, rsaInvInProgress)

		b.work.After("RemoteSourceActionJobCompleted", b.transitionDelay(), func() {
			b.tickRSAJob(jobID, rsaJobRunning, rsaJobCompleted, rsaInvSuccess)
		})
	})
}

// tickRSAJob moves a job from one status to the next together with its invocations; a deleted or
// already-advanced job is left alone.
func (b *InMemoryBackend) tickRSAJob(jobID, from, to, invStatus string) {
	b.mu.Lock("RemoteSourceActionJob-async")
	defer b.mu.Unlock()

	j, ok := b.rsaJobs.Get(jobID)
	if !ok || j.Status != from {
		return
	}

	now := time.Now().UTC()
	j.Status = to

	if to == rsaJobRunning {
		j.StartedAt = now
	} else {
		j.EndedAt = now
	}

	for _, inv := range b.rsaInvocationsByJob.Get(jobID) {
		inv.Status = invStatus

		if invStatus == rsaInvInProgress {
			inv.StartedAt = now
			logger.Load(context.Background()).Info("mgn: would run remote source action on connector",
				"job", jobID, "action", inv.ActionArn, "server", inv.ServerArn, "ssmCommand", inv.SsmCommandID)
		} else {
			inv.EndedAt = now
		}
	}
}

// ListRemoteSourceActionJobs returns a page of jobs, optionally restricted to ids.
func (b *InMemoryBackend) ListRemoteSourceActionJobs(
	accountID string, ids []string, token string, limit int,
) (page.Page[*RemoteSourceActionJob], error) {
	if err := b.checkAccount(accountID); err != nil {
		return page.Page[*RemoteSourceActionJob]{}, err
	}

	b.mu.RLock("ListRemoteSourceActionJobs")
	defer b.mu.RUnlock()

	all := b.rsaJobs.Snapshot()
	out := make([]*RemoteSourceActionJob, 0, len(all))

	for _, j := range all {
		if len(ids) == 0 || slices.Contains(ids, j.ID) {
			out = append(out, j.clone())
		}
	}

	return page.New(out, token, limit, defaultPageLimit), nil
}

// RSAInvocationFilters narrows ListRemoteSourceActionInvocations.
type RSAInvocationFilters struct {
	ActionArns []string
	ServerArns []string
	Statuses   []string
}

// ListRemoteSourceActionInvocations returns a page of a job's invocations.
func (b *InMemoryBackend) ListRemoteSourceActionInvocations(
	accountID, jobID string, f RSAInvocationFilters, token string, limit int,
) (page.Page[*RemoteSourceActionInvocation], error) {
	if err := b.checkAccount(accountID); err != nil {
		return page.Page[*RemoteSourceActionInvocation]{}, err
	}

	for _, s := range f.Statuses {
		if !slices.Contains(rsaInvStatuses(), s) {
			return page.Page[*RemoteSourceActionInvocation]{}, validationError("unknown invocation status " + s)
		}
	}

	b.mu.RLock("ListRemoteSourceActionInvocations")
	defer b.mu.RUnlock()

	if _, ok := b.rsaJobs.Get(jobID); !ok {
		return page.Page[*RemoteSourceActionInvocation]{}, notFoundError(resourceRSAJob, jobID)
	}

	invs := slices.Clone(b.rsaInvocationsByJob.Get(jobID))
	slices.SortFunc(invs, func(x, y *RemoteSourceActionInvocation) int {
		return strings.Compare(rsaInvocationKeyFn(x), rsaInvocationKeyFn(y))
	})

	out := make([]*RemoteSourceActionInvocation, 0, len(invs))

	for _, inv := range invs {
		if matchesRSAInvocation(inv, f) {
			cp := *inv
			out = append(out, &cp)
		}
	}

	return page.New(out, token, limit, defaultPageLimit), nil
}

func matchesRSAInvocation(inv *RemoteSourceActionInvocation, f RSAInvocationFilters) bool {
	return (len(f.ActionArns) == 0 || slices.Contains(f.ActionArns, inv.ActionArn)) &&
		(len(f.ServerArns) == 0 || slices.Contains(f.ServerArns, inv.ServerArn)) &&
		(len(f.Statuses) == 0 || slices.Contains(f.Statuses, inv.Status))
}

// ListRemoteSourceActionInvocationResults returns, per action, the latest invocation on a source server.
func (b *InMemoryBackend) ListRemoteSourceActionInvocationResults(
	accountID, sourceServerID, token string, limit int,
) (page.Page[*RemoteSourceActionInvocationResult], error) {
	if err := b.checkAccount(accountID); err != nil {
		return page.Page[*RemoteSourceActionInvocationResult]{}, err
	}

	b.mu.RLock("ListRemoteSourceActionInvocationResults")
	defer b.mu.RUnlock()

	srv, ok := b.sourceServers.Get(sourceServerID)
	if !ok {
		return page.Page[*RemoteSourceActionInvocationResult]{}, notFoundError(resourceSourceServer, sourceServerID)
	}

	latest := map[string]*RemoteSourceActionInvocation{}

	for _, inv := range b.rsaInvocations.Snapshot() {
		if inv.ServerArn != srv.Arn {
			continue
		}

		if cur, seen := latest[inv.ActionArn]; !seen || inv.CreatedAt.After(cur.CreatedAt) {
			latest[inv.ActionArn] = inv
		}
	}

	out := make([]*RemoteSourceActionInvocationResult, 0, len(latest))

	for actionArn, inv := range latest {
		id, _ := resourceIDFromARN(actionArn, ":remote-source-action/")
		out = append(out, &RemoteSourceActionInvocationResult{
			ConnectorOwnerAccountID: b.accountID, RemoteSourceActionID: id,
			Status: inv.Status, StartedAt: inv.StartedAt, EndedAt: inv.EndedAt,
		})
	}

	slices.SortFunc(out, func(x, y *RemoteSourceActionInvocationResult) int {
		return strings.Compare(x.RemoteSourceActionID, y.RemoteSourceActionID)
	})

	return page.New(out, token, limit, defaultPageLimit), nil
}
