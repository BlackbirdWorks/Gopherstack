package sagemaker

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

const (
	sessionStatusCreated       = "Created"
	sessionStatusBlocked       = "Blocked"
	sessionStatusRunning       = "Running"
	sessionStatusScheduled     = "Scheduled"
	sessionStatusStopping      = "Stopping"
	sessionStatusStopped       = "Stopped"
	sessionStatusDeleting      = "Deleting"
	sessionStatusFailed        = "Failed"
	sessionStatusExpired       = "Expired"
	sessionStatusDeleteFailure = "DeletionFailed"
)

// LoraConfig holds Low-Rank Adaptation parameters.
type LoraConfig struct {
	Alpha *int32 `json:"Alpha"`
	Rank  *int32 `json:"Rank"`
}

// TrainingSessionModelConfig identifies the base model.
type TrainingSessionModelConfig struct {
	AcceptEula   *bool  `json:"AcceptEula,omitempty"`
	BaseModelArn string `json:"BaseModelArn"`
}

// TrainingSessionS3Location is where session outputs are written.
type TrainingSessionS3Location struct {
	Path      string `json:"Path,omitempty"`
	KmsKeyArn string `json:"KmsKeyArn,omitempty"`
}

// TrainingSessionOutputConfig is the output configuration of a session.
type TrainingSessionOutputConfig struct {
	S3Location *TrainingSessionS3Location `json:"S3Location"`
}

// TrainingSession fine-tunes a foundation model with LoRA.
type TrainingSession struct {
	CreationTime         awstime.EpochTime           `json:"CreationTime"`
	LastModifiedTime     awstime.EpochTime           `json:"LastModifiedTime"`
	EndTime              *awstime.EpochTime          `json:"EndTime,omitempty"`
	Tags                 map[string]string           `json:"Tags,omitempty"`
	LoraConfig           LoraConfig                  `json:"LoraConfig"`
	ModelConfig          TrainingSessionModelConfig  `json:"ModelConfig"`
	OutputConfig         TrainingSessionOutputConfig `json:"OutputConfig"`
	VpcConfig            *VpcConfig                  `json:"VpcConfig,omitempty"`
	Arn                  string                      `json:"TrainingSessionArn"`
	Name                 string                      `json:"TrainingSessionName"`
	Status               string                      `json:"TrainingSessionStatus"`
	RoleArn              string                      `json:"RoleArn"`
	ModelPackageGroupArn string                      `json:"ModelPackageGroupArn,omitempty"`
}

func trainingSessionKey(v *TrainingSession) string { return v.Name }

func cloneTrainingSession(s *TrainingSession) *TrainingSession {
	cp := *s
	if s.VpcConfig != nil {
		vc := *s.VpcConfig
		vc.SecurityGroupIDs = slices.Clone(vc.SecurityGroupIDs)
		vc.Subnets = slices.Clone(vc.Subnets)
		cp.VpcConfig = &vc
	}

	return &cp
}

func (b *InMemoryBackend) trainingSessionsStore(r string) *store.Table[TrainingSession] {
	return regionTable(b.registry, b.trainingSessions, "trainingSessions", r, trainingSessionKey)
}

func (b *InMemoryBackend) trainingSessionsStoreRO(r string) *store.Table[TrainingSession] {
	return regionTableRO(b.trainingSessions, r, trainingSessionKey)
}

// CreateTrainingSessionOptions holds CreateTrainingSession input.
type CreateTrainingSessionOptions struct {
	LoraConfig           LoraConfig
	Tags                 map[string]string
	VpcConfig            *VpcConfig
	OutputConfig         TrainingSessionOutputConfig
	ModelConfig          TrainingSessionModelConfig
	Name                 string
	RoleArn              string
	ModelPackageGroupArn string
}

func (o CreateTrainingSessionOptions) validate() error {
	if o.LoraConfig.Alpha == nil || o.LoraConfig.Rank == nil || *o.LoraConfig.Alpha < 1 || *o.LoraConfig.Rank < 1 {
		return validationErr("LoraConfig requires positive Alpha and Rank")
	}

	if o.ModelConfig.BaseModelArn == "" {
		return validationErr("ModelConfig.BaseModelArn is required")
	}

	if o.OutputConfig.S3Location == nil || !strings.HasPrefix(o.OutputConfig.S3Location.Path, "s3://") {
		return validationErr("OutputConfig.S3Location.Path must be an s3:// URI")
	}

	if v := o.VpcConfig; v != nil && (len(v.SecurityGroupIDs) == 0 || len(v.Subnets) == 0) {
		return validationErr("VpcConfig requires SecurityGroupIds and Subnets")
	}

	if len(o.Name) > routerMaxNameLen || !resourceNamePattern.MatchString(o.Name) {
		return validationErr("TrainingSessionName must be 1 to %d alphanumeric or hyphen characters", routerMaxNameLen)
	}

	return nil
}

// CreateTrainingSession creates a session in Created status; it moves to Running shortly after.
func (b *InMemoryBackend) CreateTrainingSession(
	ctx context.Context,
	opts CreateTrainingSessionOptions,
) (string, error) {
	if err := opts.validate(); err != nil {
		return "", err
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("CreateTrainingSession")
	defer b.mu.Unlock()

	tbl := b.trainingSessionsStore(region)
	if _, ok := tbl.Get(opts.Name); ok {
		return "", resourceInUse("training session %q already exists", opts.Name)
	}

	if g := opts.ModelPackageGroupArn; g != "" {
		if _, ok := b.modelPackageGroupARNIndexStoreRO(region)[g]; !ok {
			return "", resourceNotFound("model package group", g)
		}
	}

	now := awstime.NewEpochTime(time.Now())
	sessionARN := arn.Build(sagemakerService, region, b.accountID, "training-session/"+opts.Name)
	tbl.Put(&TrainingSession{
		Arn:                  sessionARN,
		Name:                 opts.Name,
		Status:               sessionStatusCreated,
		RoleArn:              opts.RoleArn,
		LoraConfig:           opts.LoraConfig,
		ModelConfig:          opts.ModelConfig,
		OutputConfig:         opts.OutputConfig,
		ModelPackageGroupArn: opts.ModelPackageGroupArn,
		VpcConfig:            opts.VpcConfig,
		Tags:                 mergeTags(nil, opts.Tags),
		CreationTime:         now,
		LastModifiedTime:     now,
	})
	b.moveSessionLocked(region, opts.Name, sessionStatusCreated, sessionStatusRunning)

	return sessionARN, nil
}

func (b *InMemoryBackend) moveSessionLocked(region, name, from, to string) {
	b.advanceLocked("TrainingSession.transition", func() {
		cur, ok := b.trainingSessionsStore(region).Get(name)
		if !ok || cur.Status != from {
			return
		}

		now := awstime.NewEpochTime(time.Now())
		cur.Status = to
		cur.LastModifiedTime = now

		if to == sessionStatusStopped {
			cur.EndTime = &now
		}
	})
}

// DescribeTrainingSession returns a session by name.
func (b *InMemoryBackend) DescribeTrainingSession(ctx context.Context, name string) (*TrainingSession, error) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("DescribeTrainingSession")
	defer b.mu.RUnlock()

	s, ok := b.trainingSessionsStoreRO(region).Get(name)
	if !ok {
		return nil, resourceNotFound("training session", name)
	}

	return cloneTrainingSession(s), nil
}

// StopTrainingSession moves a live session to Stopping, then Stopped.
func (b *InMemoryBackend) StopTrainingSession(ctx context.Context, name string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("StopTrainingSession")
	defer b.mu.Unlock()

	s, ok := b.trainingSessionsStore(region).Get(name)
	if !ok {
		return resourceNotFound("training session", name)
	}

	switch s.Status {
	case sessionStatusStopping, sessionStatusStopped:
		return nil
	case sessionStatusCreated, sessionStatusBlocked, sessionStatusRunning, sessionStatusScheduled:
	default:
		return validationErr("training session %q is %s and can't be stopped", name, s.Status)
	}

	s.Status = sessionStatusStopping
	s.LastModifiedTime = awstime.NewEpochTime(time.Now())
	b.moveSessionLocked(region, name, sessionStatusStopping, sessionStatusStopped)

	return nil
}

// DeleteTrainingSession deletes a session that is not running.
func (b *InMemoryBackend) DeleteTrainingSession(ctx context.Context, name string) error {
	region := getRegion(ctx, b.region)

	b.mu.Lock("DeleteTrainingSession")
	defer b.mu.Unlock()

	s, ok := b.trainingSessionsStore(region).Get(name)
	if !ok {
		return resourceNotFound("training session", name)
	}

	switch s.Status {
	case sessionStatusStopped,
		sessionStatusFailed,
		sessionStatusExpired,
		sessionStatusCreated,
		sessionStatusDeleteFailure:
	case sessionStatusDeleting:
		return nil
	default:
		return resourceInUse("training session %q is %s; stop it before deleting", name, s.Status)
	}

	s.Status = sessionStatusDeleting
	b.advanceLocked("DeleteTrainingSession.transition", func() {
		if cur, found := b.trainingSessionsStore(region).Get(name); found && cur.Status == sessionStatusDeleting {
			b.trainingSessionsStore(region).Delete(name)
		}
	})

	return nil
}

// ListTrainingSessionsParams holds ListTrainingSessions filters.
type ListTrainingSessionsParams struct {
	CreationTimeAfter  *time.Time
	CreationTimeBefore *time.Time
	NameContains       string
	StatusEquals       string
	NextToken          string
	MaxResults         int32
}

// ListTrainingSessions lists sessions, newest first.
func (b *InMemoryBackend) ListTrainingSessions(
	ctx context.Context,
	p ListTrainingSessionsParams,
) ([]*TrainingSession, string) {
	region := getRegion(ctx, b.region)

	b.mu.RLock("ListTrainingSessions")
	defer b.mu.RUnlock()

	var list []*TrainingSession

	for _, s := range b.trainingSessionsStoreRO(region).All() {
		if (p.NameContains != "" && !strings.Contains(strings.ToLower(s.Name), strings.ToLower(p.NameContains))) ||
			(p.StatusEquals != "" && s.Status != p.StatusEquals) ||
			!timeWindowOK(s.CreationTime.Time, p.CreationTimeAfter, p.CreationTimeBefore) {
			continue
		}

		list = append(list, cloneTrainingSession(s))
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreationTime.Equal(list[j].CreationTime.Time) {
			return list[i].CreationTime.After(list[j].CreationTime.Time)
		}

		return list[i].Name < list[j].Name
	})

	return paginateSlice(list, p.NextToken, p.MaxResults)
}
