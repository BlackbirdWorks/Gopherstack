package kafka

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	AssessmentTypeUpdateBrokerType = "UPDATE_BROKER_TYPE"

	AssessmentStatusInProgress = "IN_PROGRESS"
	AssessmentStatusComplete   = "COMPLETE"
	AssessmentStatusDeleting   = "DELETING"

	findingCategoryInfrastructure     = "INFRASTRUCTURE"
	findingCategoryTopicConfiguration = "TOPIC_CONFIGURATION"
	findingCategoryCapacity           = "CAPACITY"
	findingCategoryHealth             = "HEALTH"
	findingCategoryBrokerConfig       = "BROKER_CONFIGURATION"

	findingSeverityError   = "ERROR"
	findingSeverityWarning = "WARNING"
	findingSeverityInfo    = "INFO"

	maxStoredFindings = 100
	minReplication    = 2
)

func findingCategories() []string {
	return []string{
		findingCategoryInfrastructure, findingCategoryBrokerConfig, findingCategoryTopicConfiguration,
		findingCategoryCapacity, findingCategoryHealth,
	}
}

func findingSeverities() []string {
	return []string{findingSeverityError, findingSeverityWarning, findingSeverityInfo}
}

// FindingRemediation is the remediation block of an assessment finding.
type FindingRemediation struct {
	Action           string `json:"action,omitempty"`
	DocumentationURL string `json:"documentationUrl,omitempty"`
}

// AssessmentFinding is one finding produced by an assessment scan.
type AssessmentFinding struct {
	Remediation *FindingRemediation `json:"remediation,omitempty"`
	Category    string              `json:"category"`
	FindingID   string              `json:"findingId"`
	Message     string              `json:"message"`
	Resource    string              `json:"resource,omitempty"`
	Severity    string              `json:"severity"`
}

// AssessmentSummary aggregates the findings of an assessment.
type AssessmentSummary struct {
	ByCategory          map[string]int32 `json:"byCategory"`
	BySeverity          map[string]int32 `json:"bySeverity"`
	FindingsCapped      bool             `json:"findingsCapped"`
	HasBlockingFindings bool             `json:"hasBlockingFindings"`
	TotalFindings       int32            `json:"totalFindings"`
}

// Assessment is a stored cluster assessment.
type Assessment struct {
	Tags               map[string]string   `json:"tags,omitempty"`
	Summary            *AssessmentSummary  `json:"summary,omitempty"`
	CompleteAt         time.Time           `json:"completeAt"`
	AssessmentArn      string              `json:"assessmentArn"`
	ClusterArn         string              `json:"clusterArn"`
	AssessmentType     string              `json:"assessmentType"`
	TargetInstanceType string              `json:"targetInstanceType,omitempty"`
	Status             string              `json:"status"`
	CreationTime       string              `json:"creationTime"`
	CompletionTime     string              `json:"completionTime,omitempty"`
	Findings           []AssessmentFinding `json:"findings,omitempty"`
}

func assessmentKeyFn(a *Assessment) string             { return a.AssessmentArn }
func assessmentClusterIndexKeyFn(a *Assessment) string { return a.ClusterArn }

// clusterChildARN builds arn:...:{kind}/{clusterName}/{clusterUUID}/{id} from a cluster ARN.
func clusterChildARN(clusterArn, kind, id string) string {
	prefix, clusterPath, ok := strings.Cut(clusterArn, ":cluster/")
	if !ok {
		return clusterArn + "/" + kind + "/" + id
	}

	return prefix + ":" + kind + "/" + clusterPath + "/" + id
}

func cloneAssessment(a *Assessment) *Assessment {
	cp := *a
	cp.Tags = nonNilTagsCopy(a.Tags)
	cp.Findings = slices.Clone(a.Findings)

	if a.Summary != nil {
		s := *a.Summary
		s.ByCategory = copyCounts(a.Summary.ByCategory)
		s.BySeverity = copyCounts(a.Summary.BySeverity)
		cp.Summary = &s
	}

	return &cp
}

func copyCounts(m map[string]int32) map[string]int32 {
	out := make(map[string]int32, len(m))
	maps.Copy(out, m)

	return out
}

// viewAssessment reports IN_PROGRESS until the lifecycle deadline passes.
func (b *InMemoryBackend) viewAssessment(a *Assessment) *Assessment {
	cp := cloneAssessment(a)

	if a.Status == AssessmentStatusInProgress && !b.now().Before(a.CompleteAt) {
		cp.Status = AssessmentStatusComplete
		cp.CompletionTime = a.CompleteAt.UTC().Format(time.RFC3339)
	}

	return cp
}

// CreateAssessment scans the cluster against a target broker type and stores the findings.
func (b *InMemoryBackend) CreateAssessment(
	_ context.Context,
	clusterArn, assessmentType, targetInstanceType string,
	tags map[string]string,
) (*Assessment, error) {
	if assessmentType != AssessmentTypeUpdateBrokerType {
		return nil, fmt.Errorf("assessmentType %q is invalid: %w", assessmentType, ErrValidation)
	}

	if targetInstanceType == "" {
		return nil, fmt.Errorf("assessmentParameters.targetInstanceType is required: %w", ErrValidation)
	}

	if !strings.HasPrefix(targetInstanceType, "kafka.") && !strings.HasPrefix(targetInstanceType, "express.") {
		return nil, fmt.Errorf("targetInstanceType %q is invalid: %w", targetInstanceType, ErrValidation)
	}

	b.mu.Lock("CreateAssessment")
	defer b.mu.Unlock()

	cluster, ok := b.clusters.Get(clusterArn)
	if !ok {
		return nil, ErrNotFound
	}

	if cluster.Serverless != nil {
		return nil, fmt.Errorf("serverless clusters have no brokers to assess: %w", ErrValidation)
	}

	now := b.now()
	findings, summary := scanBrokerTypeChange(
		b.viewCluster(cluster),
		b.topicsByCluster.Get(clusterArn),
		targetInstanceType,
	)
	a := &Assessment{
		AssessmentArn:      clusterChildARN(clusterArn, "assessment", awsid.New("")),
		ClusterArn:         clusterArn,
		AssessmentType:     assessmentType,
		TargetInstanceType: targetInstanceType,
		Status:             AssessmentStatusInProgress,
		CreationTime:       now.UTC().Format(time.RFC3339),
		CompleteAt:         now.Add(b.lifecycleDelay),
		Tags:               nonNilTagsCopy(tags),
		Findings:           findings,
		Summary:            summary,
	}

	if b.lifecycleDelay <= 0 {
		a.Status = AssessmentStatusComplete
		a.CompletionTime = a.CreationTime
	}

	b.assessments.Put(a)

	out := cloneAssessment(a)
	out.Status = AssessmentStatusInProgress

	return out, nil
}

// brokerPartitionLimit is the recommended partitions-per-broker for an instance size.
func brokerPartitionLimit(instanceType string) int32 {
	const (
		small  = 300
		medium = 1000
		large  = 2000
		xlarge = 4000
	)

	switch {
	case strings.HasSuffix(instanceType, ".small") || strings.HasSuffix(instanceType, ".micro"):
		return small
	case strings.HasSuffix(instanceType, ".large") || strings.HasSuffix(instanceType, ".xlarge"):
		return medium
	case strings.HasSuffix(instanceType, ".2xlarge"):
		return large
	}

	return xlarge
}

func scanBrokerTypeChange(cluster *Cluster, topics []*Topic, target string) ([]AssessmentFinding, *AssessmentSummary) {
	const docs = "https://docs.aws.amazon.com/msk/latest/developerguide/msk-update-broker-type.html"

	current := cluster.BrokerNodeGroupInfo.InstanceType
	var findings []AssessmentFinding

	add := func(category, severity, id, message, resource, action string) {
		findings = append(findings, AssessmentFinding{
			Category: category, Severity: severity, FindingID: id, Message: message, Resource: resource,
			Remediation: &FindingRemediation{Action: action, DocumentationURL: docs},
		})
	}

	if cluster.State != ClusterStateActive {
		add(findingCategoryHealth, findingSeverityError, "CLUSTER_NOT_ACTIVE",
			fmt.Sprintf("cluster is %s; only ACTIVE clusters can change broker type", cluster.State),
			cluster.ClusterArn, "Wait for the cluster to become ACTIVE and re-run the assessment.")
	}

	switch {
	case target == current:
		add(findingCategoryInfrastructure, findingSeverityInfo, "SAME_INSTANCE_TYPE",
			"target instance type equals the current broker type; no change would be made",
			cluster.ClusterArn, "Choose a different target instance type.")
	case strings.HasPrefix(current, expressInstanceTypePrefix) != strings.HasPrefix(target, expressInstanceTypePrefix):
		add(findingCategoryInfrastructure, findingSeverityWarning, "BROKER_FAMILY_CHANGE",
			fmt.Sprintf("changing from %s to %s switches between Standard and Express brokers", current, target),
			cluster.ClusterArn, "Use StartTopicReassignment to move topics between broker families.")
	}

	var partitions int32

	for _, t := range topics {
		partitions += t.PartitionCount

		if t.ReplicationFactor < minReplication {
			add(findingCategoryTopicConfiguration, findingSeverityError, "TOPIC_REPLICATION_FACTOR",
				fmt.Sprintf("topic %s has replication factor %d; a rolling broker replacement makes it unavailable",
					t.TopicName, t.ReplicationFactor),
				t.TopicArn, "Increase the replication factor to at least 2.")
		}
	}

	if brokers := max(cluster.NumberOfBrokerNodes, 1); partitions/brokers > brokerPartitionLimit(target) {
		add(findingCategoryCapacity, findingSeverityWarning, "PARTITIONS_PER_BROKER",
			fmt.Sprintf("%d partitions per broker exceeds the recommended %d for %s",
				partitions/brokers, brokerPartitionLimit(target), target),
			cluster.ClusterArn, "Choose a larger instance type or reduce the partition count.")
	}

	return summarizeFindings(findings)
}

func summarizeFindings(findings []AssessmentFinding) ([]AssessmentFinding, *AssessmentSummary) {
	s := &AssessmentSummary{ByCategory: map[string]int32{}, BySeverity: map[string]int32{}}

	for _, f := range findings {
		s.ByCategory[f.Category]++
		s.BySeverity[f.Severity]++

		if f.Severity == findingSeverityError {
			s.HasBlockingFindings = true
		}
	}

	s.TotalFindings = int32(len(findings) & math.MaxInt32)
	if len(findings) > maxStoredFindings {
		findings = findings[:maxStoredFindings]
		s.FindingsCapped = true
	}

	return findings, s
}

func (b *InMemoryBackend) assessmentLocked(clusterArn, assessmentArn string) (*Assessment, error) {
	a, ok := b.assessments.Get(assessmentArn)
	if !ok || a.ClusterArn != clusterArn {
		return nil, ErrNotFound
	}

	return a, nil
}

// DescribeAssessment returns one assessment.
func (b *InMemoryBackend) DescribeAssessment(_ context.Context, clusterArn, assessmentArn string) (*Assessment, error) {
	b.mu.RLock("DescribeAssessment")
	defer b.mu.RUnlock()

	a, err := b.assessmentLocked(clusterArn, assessmentArn)
	if err != nil {
		return nil, err
	}

	return b.viewAssessment(a), nil
}

// DeleteAssessment removes an assessment.
func (b *InMemoryBackend) DeleteAssessment(_ context.Context, clusterArn, assessmentArn string) (*Assessment, error) {
	b.mu.Lock("DeleteAssessment")
	defer b.mu.Unlock()

	a, err := b.assessmentLocked(clusterArn, assessmentArn)
	if err != nil {
		return nil, err
	}

	out := cloneAssessment(a)
	out.Status = AssessmentStatusDeleting
	b.assessments.Delete(assessmentArn)

	return out, nil
}

// ListAssessments lists a cluster's assessments, optionally filtered by type.
func (b *InMemoryBackend) ListAssessments(_ context.Context, clusterArn, assessmentType string) ([]*Assessment, error) {
	if assessmentType != "" && assessmentType != AssessmentTypeUpdateBrokerType {
		return nil, fmt.Errorf("assessmentType %q is invalid: %w", assessmentType, ErrValidation)
	}

	b.mu.RLock("ListAssessments")
	defer b.mu.RUnlock()

	if !b.clusters.Has(clusterArn) {
		return nil, ErrNotFound
	}

	var out []*Assessment

	for _, a := range b.assessmentsByCluster.Get(clusterArn) {
		out = append(out, b.viewAssessment(a))
	}

	slices.SortFunc(out, func(x, y *Assessment) int { return strings.Compare(x.AssessmentArn, y.AssessmentArn) })

	return out, nil
}

// ListAssessmentFindings returns a completed assessment's findings filtered by category and severity.
func (b *InMemoryBackend) ListAssessmentFindings(
	_ context.Context,
	clusterArn, assessmentArn, category, severity string,
) ([]AssessmentFinding, error) {
	if category != "" && !slices.Contains(findingCategories(), category) {
		return nil, fmt.Errorf("category %q is invalid: %w", category, ErrValidation)
	}

	if severity != "" && !slices.Contains(findingSeverities(), severity) {
		return nil, fmt.Errorf("severity %q is invalid: %w", severity, ErrValidation)
	}

	b.mu.RLock("ListAssessmentFindings")
	defer b.mu.RUnlock()

	a, err := b.assessmentLocked(clusterArn, assessmentArn)
	if err != nil {
		return nil, err
	}

	if b.viewAssessment(a).Status != AssessmentStatusComplete {
		return nil, fmt.Errorf("assessment %s has not completed: %w", assessmentArn, ErrAlreadyExists)
	}

	var out []AssessmentFinding

	for _, f := range a.Findings {
		if (category == "" || f.Category == category) && (severity == "" || f.Severity == severity) {
			out = append(out, f)
		}
	}

	return out, nil
}
