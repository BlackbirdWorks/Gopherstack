package kafka

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	ReassignmentStatusPending    = "PENDING"
	ReassignmentStatusInProgress = "IN_PROGRESS"
	ReassignmentStatusStopping   = "STOPPING"
	ReassignmentStatusComplete   = "COMPLETE"
	ReassignmentStatusStopped    = "STOPPED"

	maxReassignmentPatterns = 10
)

func reassignmentStatuses() []string {
	return []string{
		ReassignmentStatusPending, ReassignmentStatusInProgress, ReassignmentStatusStopping,
		ReassignmentStatusComplete, "FAILED", ReassignmentStatusStopped,
	}
}

// TopicReassignment is a stored partition reassignment between broker types.
type TopicReassignment struct {
	StartedAt          time.Time `json:"startedAt"`
	StoppedAt          time.Time `json:"stoppedAt"`
	OperationArn       string    `json:"operationArn"`
	ClusterArn         string    `json:"clusterArn"`
	TargetInstanceType string    `json:"targetInstanceType"`
	ClientToken        string    `json:"clientToken,omitempty"`
	CreationTime       string    `json:"creationTime"`
	TopicsToInclude    []string  `json:"topicsToInclude"`
	TopicsToExclude    []string  `json:"topicsToExclude,omitempty"`
	TopicPartitions    []int32   `json:"topicPartitions"`
	DurationNanos      int64     `json:"durationNanos"`
}

// TopicReassignmentView is a reassignment with its time-derived progress.
type TopicReassignmentView struct {
	*TopicReassignment
	Status             string
	LastUpdateTime     string
	CompletedTopics    int32
	MigratedPartitions int32
	TotalTopics        int32
	TotalPartitions    int32
}

func topicReassignmentKeyFn(r *TopicReassignment) string             { return r.OperationArn }
func topicReassignmentClusterIndexKeyFn(r *TopicReassignment) string { return r.ClusterArn }

func cloneTopicReassignment(r *TopicReassignment) *TopicReassignment {
	cp := *r
	cp.TopicsToInclude = slices.Clone(r.TopicsToInclude)
	cp.TopicsToExclude = slices.Clone(r.TopicsToExclude)
	cp.TopicPartitions = slices.Clone(r.TopicPartitions)

	return &cp
}

// viewTopicReassignment derives status and progress from the clock: PENDING at start, IN_PROGRESS
// while topics migrate one by one, COMPLETE after the duration; a stop freezes progress.
func (b *InMemoryBackend) viewTopicReassignment(r *TopicReassignment) *TopicReassignmentView {
	v := &TopicReassignmentView{
		TopicReassignment: cloneTopicReassignment(r),
		TotalTopics:       int32(len(r.TopicPartitions) & math.MaxInt32),
	}

	for _, p := range r.TopicPartitions {
		v.TotalPartitions += p
	}

	now := b.now()
	elapsed := now.Sub(r.StartedAt)
	stopped := !r.StoppedAt.IsZero()

	if stopped {
		elapsed = r.StoppedAt.Sub(r.StartedAt)
	}

	duration := time.Duration(r.DurationNanos)
	done := duration <= 0 || elapsed >= duration

	v.Status = reassignmentStatus(r, now, elapsed, done)
	v.LastUpdateTime = r.StartedAt.Add(max(elapsed, 0)).UTC().Format(time.RFC3339)

	switch {
	case done && !stopped:
		v.CompletedTopics, v.MigratedPartitions = v.TotalTopics, v.TotalPartitions
	case duration > 0 && elapsed > 0:
		v.CompletedTopics, v.MigratedPartitions = migratedProgress(
			r.TopicPartitions,
			v.TotalPartitions,
			elapsed,
			duration,
		)
	}

	return v
}

func reassignmentStatus(r *TopicReassignment, now time.Time, elapsed time.Duration, done bool) string {
	stopped := !r.StoppedAt.IsZero()

	switch {
	case stopped && !now.Before(r.StoppedAt.Add(time.Duration(r.DurationNanos))):
		return ReassignmentStatusStopped
	case stopped:
		return ReassignmentStatusStopping
	case done:
		return ReassignmentStatusComplete
	case elapsed <= 0:
		return ReassignmentStatusPending
	}

	return ReassignmentStatusInProgress
}

func migratedProgress(partitions []int32, total int32, elapsed, duration time.Duration) (int32, int32) {
	budget := int64(total) * int64(elapsed) / int64(duration)

	var topics, migrated int32

	for _, p := range partitions {
		if int64(migrated)+int64(p) > budget {
			break
		}

		migrated += p
		topics++
	}

	return topics, migrated
}

func selectTopicPartitions(topics []*Topic, inc, exc []*regexp.Regexp) []int32 {
	var partitions []int32

	for _, t := range topics {
		if matchesAny(inc, t.TopicName) && !matchesAny(exc, t.TopicName) {
			partitions = append(partitions, t.PartitionCount)
		}
	}

	return partitions
}

func compilePatterns(field string, patterns []string) ([]*regexp.Regexp, error) {
	if len(patterns) > maxReassignmentPatterns {
		return nil, fmt.Errorf("%s accepts at most %d patterns: %w", field, maxReassignmentPatterns, ErrValidation)
	}

	out := make([]*regexp.Regexp, 0, len(patterns))

	for _, p := range patterns {
		re, err := regexp.Compile("^(?:" + p + ")$")
		if err != nil {
			return nil, fmt.Errorf("%s pattern %q is not a valid regular expression: %w", field, p, ErrValidation)
		}

		out = append(out, re)
	}

	return out, nil
}

func matchesAny(res []*regexp.Regexp, name string) bool {
	return slices.ContainsFunc(res, func(re *regexp.Regexp) bool { return re.MatchString(name) })
}

// reassignmentTypesLocked lists the broker types present in the cluster: its current type and the
// types it was moved away from by UpdateBrokerType.
func (b *InMemoryBackend) reassignmentTypesLocked(c *Cluster) []string {
	types := []string{c.BrokerNodeGroupInfo.InstanceType}

	for _, op := range b.clusterOperationsByCluster.Get(c.ClusterArn) {
		if op.OperationType == "UPDATE_BROKER_TYPE" && op.SourceClusterInfo != nil {
			types = append(types, op.SourceClusterInfo.InstanceType)
		}
	}

	return types
}

func (b *InMemoryBackend) reassignmentActiveLocked(clusterArn string) bool {
	for _, r := range b.topicReassignmentsByCluster.Get(clusterArn) {
		switch b.viewTopicReassignment(r).Status {
		case ReassignmentStatusPending, ReassignmentStatusInProgress, ReassignmentStatusStopping:
			return true
		}
	}

	return false
}

// StartTopicReassignment selects the cluster's topics by include/exclude regex and starts moving them.
func (b *InMemoryBackend) StartTopicReassignment(
	_ context.Context,
	clusterArn, targetInstanceType, clientToken string,
	include, exclude []string,
) (*TopicReassignmentView, error) {
	if targetInstanceType == "" || len(include) == 0 {
		return nil, fmt.Errorf("targetInstanceType and topicsToInclude are required: %w", ErrValidation)
	}

	inc, err := compilePatterns("topicsToInclude", include)
	if err != nil {
		return nil, err
	}

	exc, err := compilePatterns("topicsToExclude", exclude)
	if err != nil {
		return nil, err
	}

	b.mu.Lock("StartTopicReassignment")
	defer b.mu.Unlock()

	cluster, ok := b.clusters.Get(clusterArn)
	if !ok {
		return nil, ErrNotFound
	}

	if clientToken != "" {
		for _, r := range b.topicReassignmentsByCluster.Get(clusterArn) {
			if r.ClientToken == clientToken {
				return b.viewTopicReassignment(r), nil
			}
		}
	}

	if cluster.Serverless != nil || !slices.Contains(b.reassignmentTypesLocked(cluster), targetInstanceType) {
		return nil, fmt.Errorf(
			"targetInstanceType %q does not exist in the cluster: %w",
			targetInstanceType,
			ErrValidation,
		)
	}

	if b.reassignmentActiveLocked(clusterArn) {
		return nil, ErrReassignmentInProgress
	}

	partitions := selectTopicPartitions(b.topicsByCluster.Get(clusterArn), inc, exc)
	now := b.now()
	r := &TopicReassignment{
		OperationArn:       clusterChildARN(clusterArn, "topic-reassignment", awsid.New("")),
		ClusterArn:         clusterArn,
		TargetInstanceType: targetInstanceType,
		ClientToken:        clientToken,
		CreationTime:       now.UTC().Format(time.RFC3339),
		StartedAt:          now,
		TopicsToInclude:    slices.Clone(include),
		TopicsToExclude:    slices.Clone(exclude),
		TopicPartitions:    partitions,
		DurationNanos:      int64(b.lifecycleDelay),
	}
	b.topicReassignments.Put(r)

	v := b.viewTopicReassignment(r)
	if b.lifecycleDelay <= 0 {
		v.Status = ReassignmentStatusPending
	}

	return v, nil
}

func (b *InMemoryBackend) reassignmentLocked(clusterArn, operationArn string) (*TopicReassignment, error) {
	r, ok := b.topicReassignments.Get(operationArn)
	if !ok || r.ClusterArn != clusterArn {
		return nil, ErrNotFound
	}

	return r, nil
}

// DescribeTopicReassignment returns one reassignment with its current progress.
func (b *InMemoryBackend) DescribeTopicReassignment(
	_ context.Context,
	clusterArn, operationArn string,
) (*TopicReassignmentView, error) {
	b.mu.RLock("DescribeTopicReassignment")
	defer b.mu.RUnlock()

	r, err := b.reassignmentLocked(clusterArn, operationArn)
	if err != nil {
		return nil, err
	}

	return b.viewTopicReassignment(r), nil
}

// StopTopicReassignment freezes an active reassignment.
func (b *InMemoryBackend) StopTopicReassignment(
	_ context.Context,
	clusterArn, operationArn string,
) (*TopicReassignmentView, error) {
	b.mu.Lock("StopTopicReassignment")
	defer b.mu.Unlock()

	r, err := b.reassignmentLocked(clusterArn, operationArn)
	if err != nil {
		return nil, err
	}

	switch b.viewTopicReassignment(r).Status {
	case ReassignmentStatusPending, ReassignmentStatusInProgress:
	default:
		return nil, fmt.Errorf("reassignment %s is not running: %w", operationArn, ErrAlreadyExists)
	}

	r.StoppedAt = b.now()
	v := b.viewTopicReassignment(r)
	v.Status = ReassignmentStatusStopping

	return v, nil
}

// ListTopicReassignments lists a cluster's reassignments, optionally filtered by status.
func (b *InMemoryBackend) ListTopicReassignments(
	_ context.Context,
	clusterArn, statusFilter string,
) ([]*TopicReassignmentView, error) {
	if statusFilter != "" && !slices.Contains(reassignmentStatuses(), statusFilter) {
		return nil, fmt.Errorf("statusFilter %q is invalid: %w", statusFilter, ErrValidation)
	}

	b.mu.RLock("ListTopicReassignments")
	defer b.mu.RUnlock()

	if !b.clusters.Has(clusterArn) {
		return nil, ErrNotFound
	}

	var out []*TopicReassignmentView

	for _, r := range b.topicReassignmentsByCluster.Get(clusterArn) {
		if v := b.viewTopicReassignment(r); statusFilter == "" || v.Status == statusFilter {
			out = append(out, v)
		}
	}

	slices.SortFunc(out, func(x, y *TopicReassignmentView) int {
		return strings.Compare(x.OperationArn, y.OperationArn)
	})

	return out, nil
}
