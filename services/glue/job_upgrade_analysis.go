package glue

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	upgradeStatusObserving = "OBSERVING"
	upgradeStatusConsent   = "WAITING_FOR_CONSENT"
	upgradeStatusUpgrading = "UPGRADING"
	upgradeStatusSucceeded = "SUCCEEDED"
	upgradeStatusFailed    = "FAILED"
	upgradeStatusStopped   = "STOPPED"

	commandStreaming = "gluestreaming"

	upgradeConsentApprove = "APPROVE"
	upgradeConsentDecline = "DECLINE"

	upgradeAnalysisTypeAuto = "AUTO_UPGRADE"
	upgradeTargetVersion    = "5.0"
	upgradeDefaultSource    = "0.9"

	upgradeObservationDelay = 200 * time.Millisecond
	upgradeApplyDelay       = 200 * time.Millisecond
)

func upgradeVersionOrder() []string { return []string{"0.9", "1.0", "2.0", "3.0", "4.0", "5.0"} }

// JobUpgradeAnalysis is one auto-upgrade assessment of a Glue job.
type JobUpgradeAnalysis struct {
	StartedAt          time.Time `json:"StartedAt"`
	ConsentAt          time.Time `json:"ConsentAt,omitzero"`
	AnalysisID         string    `json:"AnalysisId"`
	JobName            string    `json:"JobName"`
	Status             string    `json:"Status"`
	SourceVersion      string    `json:"SourceVersion"`
	TargetVersion      string    `json:"TargetVersion"`
	EligibilitySummary string    `json:"EligibilitySummary,omitempty"`
	EvaluationSummary  string    `json:"EvaluationSummary,omitempty"`
	ErrorMessage       string    `json:"ErrorMessage,omitempty"`
	Consent            string    `json:"Consent,omitempty"`
}

func jobUpgradeAnalysisKeyFn(v *JobUpgradeAnalysis) string { return v.AnalysisID }

func (a *JobUpgradeAnalysis) active() bool {
	switch a.Status {
	case upgradeStatusObserving, upgradeStatusConsent, upgradeStatusUpgrading:
		return true
	}

	return false
}

func upgradeVersionIndex(v string) int { return slices.Index(upgradeVersionOrder(), v) }

// upgradeFindings inspects the job definition for what a move to the target
// runtime breaks (blockers) or changes (warnings).
func upgradeFindings(j *Job, source string) ([]string, []string) {
	var blockers, warnings []string

	if j.Command.PythonVersion == "2" {
		blockers = append(blockers,
			"Python 2 is not supported on Glue "+upgradeTargetVersion+"; set Command.PythonVersion to 3")
	}

	if j.WorkerType == "" && j.MaxCapacity > 0 && j.Command.Name != "pythonshell" {
		warnings = append(warnings, "MaxCapacity is used instead of WorkerType and NumberOfWorkers; Glue "+
			upgradeTargetVersion+" recommends worker types")
	}

	if upgradeVersionIndex(source) < upgradeVersionIndex("2.0") && j.Command.Name == commandStreaming {
		warnings = append(warnings, "streaming jobs below Glue 2.0 use the legacy streaming runtime")
	}

	for _, k := range slices.Sorted(maps.Keys(j.DefaultArguments)) {
		if k == "--enable-s3-parquet-optimized-committer" && upgradeVersionIndex(source) < upgradeVersionIndex("3.0") {
			warnings = append(warnings, k+" is ignored before Glue 3.0 and enabled by default on later runtimes")
		}
	}

	return blockers, warnings
}

// advanceUpgradeLocked moves one analysis through its time-driven transitions.
func (b *InMemoryBackend) advanceUpgradeLocked(a *JobUpgradeAnalysis, now time.Time) {
	if a.Status == upgradeStatusObserving && now.Sub(a.StartedAt) >= upgradeObservationDelay {
		b.finishObservationLocked(a, now)
	}

	if a.Status == upgradeStatusUpgrading && now.Sub(a.ConsentAt) >= upgradeApplyDelay {
		b.applyUpgradeLocked(a)
	}
}

func (b *InMemoryBackend) finishObservationLocked(a *JobUpgradeAnalysis, now time.Time) {
	j, ok := b.jobs.Get(a.JobName)
	if !ok {
		a.Status = upgradeStatusFailed
		a.ErrorMessage = "job " + a.JobName + " no longer exists"

		return
	}

	blockers, warnings := upgradeFindings(j, a.SourceVersion)
	if len(blockers) > 0 {
		a.Status = upgradeStatusFailed
		a.ErrorMessage = strings.Join(blockers, "; ")
		a.EvaluationSummary = fmt.Sprintf("%d blocking issue(s) found", len(blockers))

		return
	}

	a.EvaluationSummary = fmt.Sprintf(
		"No blocking issues found for Glue %s to %s; %d warning(s)",
		a.SourceVersion, a.TargetVersion, len(warnings))
	if len(warnings) > 0 {
		a.EvaluationSummary += ": " + strings.Join(warnings, "; ")
	}

	a.Status = upgradeStatusConsent

	switch a.Consent {
	case upgradeConsentApprove:
		a.Status = upgradeStatusUpgrading
		a.ConsentAt = now
	case upgradeConsentDecline:
		a.Status = upgradeStatusStopped
	}
}

func (b *InMemoryBackend) applyUpgradeLocked(a *JobUpgradeAnalysis) {
	j, ok := b.jobs.Get(a.JobName)

	switch {
	case !ok:
		a.Status = upgradeStatusFailed
		a.ErrorMessage = "job " + a.JobName + " no longer exists"
	case j.GlueVersion != a.SourceVersion && (j.GlueVersion != "" || a.SourceVersion != upgradeDefaultSource):
		a.Status = upgradeStatusFailed
		a.ErrorMessage = fmt.Sprintf("job GlueVersion changed to %s during the analysis", j.GlueVersion)
	default:
		j.GlueVersion = a.TargetVersion
		j.LastModifiedOn = float64(b.nowLocked().Unix())
		a.Status = upgradeStatusSucceeded
	}
}

func (b *InMemoryBackend) upgradeAnalysisLocked(jobName, id string) (*JobUpgradeAnalysis, error) {
	a, ok := b.jobUpgradeAnalyses.Get(id)
	if !ok || a.JobName != jobName {
		return nil, fmt.Errorf("%w: upgrade analysis %s not found for job %s", ErrNotFound, id, jobName)
	}

	b.advanceUpgradeLocked(a, b.nowLocked())

	return a, nil
}

// StartJobUpgradeAnalysis starts a new auto-upgrade analysis for a job, or,
// when analysisID is set, delivers consent to one waiting for it.
func (b *InMemoryBackend) StartJobUpgradeAnalysis(jobName, analysisID, consent string) (string, error) {
	if jobName == "" {
		return "", fmt.Errorf("%w: JobName is required", ErrValidation)
	}

	if consent != "" && consent != upgradeConsentApprove && consent != upgradeConsentDecline {
		return "", fmt.Errorf("%w: UpgradeConsent must be APPROVE or DECLINE", ErrValidation)
	}

	b.mu.Lock("StartJobUpgradeAnalysis")
	defer b.mu.Unlock()

	j, ok := b.jobs.Get(jobName)
	if !ok {
		return "", ErrNotFound
	}

	if analysisID != "" {
		return b.resumeUpgradeLocked(jobName, analysisID, consent)
	}

	for _, existing := range b.jobUpgradeAnalyses.All() {
		if existing.JobName == jobName {
			b.advanceUpgradeLocked(existing, b.nowLocked())

			if existing.active() {
				return "", fmt.Errorf("%w: upgrade analysis %s is already in progress for job %s",
					ErrConflict, existing.AnalysisID, jobName)
			}
		}
	}

	a := newUpgradeAnalysis(j, consent, b.nowLocked())
	b.jobUpgradeAnalyses.Put(a)

	return a.AnalysisID, nil
}

func newUpgradeAnalysis(j *Job, consent string, now time.Time) *JobUpgradeAnalysis {
	source := j.GlueVersion
	if source == "" {
		source = upgradeDefaultSource
	}

	a := &JobUpgradeAnalysis{
		AnalysisID:    awsid.New("ua-"),
		JobName:       j.Name,
		Status:        upgradeStatusObserving,
		SourceVersion: source,
		TargetVersion: upgradeTargetVersion,
		StartedAt:     now,
		Consent:       consent,
	}

	switch {
	case !sparkCommand(j.Command.Name):
		a.Status = upgradeStatusFailed
		a.EligibilitySummary = "Not eligible: only glueetl and gluestreaming jobs can be upgraded"
		a.ErrorMessage = fmt.Sprintf("job command %q is not a Spark job", j.Command.Name)
	case upgradeVersionIndex(source) < 0:
		a.Status = upgradeStatusFailed
		a.EligibilitySummary = "Not eligible: unrecognized source Glue version " + source
		a.ErrorMessage = "unsupported source GlueVersion " + source
	case upgradeVersionIndex(source) >= upgradeVersionIndex(upgradeTargetVersion):
		a.Status = upgradeStatusFailed
		a.EligibilitySummary = "Not eligible: job already runs Glue " + source
		a.ErrorMessage = "job is already on the target Glue version"
	default:
		a.EligibilitySummary = fmt.Sprintf("Eligible: %s job %s can upgrade from Glue %s to Glue %s",
			j.Command.Name, j.Name, source, upgradeTargetVersion)
	}

	return a
}

func (b *InMemoryBackend) resumeUpgradeLocked(jobName, analysisID, consent string) (string, error) {
	a, err := b.upgradeAnalysisLocked(jobName, analysisID)
	if err != nil {
		return "", err
	}

	if consent == "" {
		return "", fmt.Errorf("%w: UpgradeConsent is required to resume an analysis", ErrValidation)
	}

	if a.Status != upgradeStatusConsent {
		return "", fmt.Errorf("%w: upgrade analysis %s is %s, not waiting for consent",
			ErrConflict, analysisID, a.Status)
	}

	if consent == upgradeConsentApprove {
		a.Status = upgradeStatusUpgrading
		a.ConsentAt = b.nowLocked()
	} else {
		a.Status = upgradeStatusStopped
	}

	a.Consent = consent

	return a.AnalysisID, nil
}

// GetJobUpgradeAnalysis returns the current state of an upgrade analysis.
func (b *InMemoryBackend) GetJobUpgradeAnalysis(jobName, analysisID string) (*JobUpgradeAnalysis, error) {
	if jobName == "" || analysisID == "" {
		return nil, fmt.Errorf("%w: JobName and AnalysisId are required", ErrValidation)
	}

	b.mu.Lock("GetJobUpgradeAnalysis")
	defer b.mu.Unlock()

	a, err := b.upgradeAnalysisLocked(jobName, analysisID)
	if err != nil {
		return nil, err
	}

	cp := *a

	return &cp, nil
}

// StopJobUpgradeAnalysis stops an analysis that has not finished.
func (b *InMemoryBackend) StopJobUpgradeAnalysis(jobName, analysisID string) error {
	if jobName == "" || analysisID == "" {
		return fmt.Errorf("%w: JobName and AnalysisId are required", ErrValidation)
	}

	b.mu.Lock("StopJobUpgradeAnalysis")
	defer b.mu.Unlock()

	a, err := b.upgradeAnalysisLocked(jobName, analysisID)
	if err != nil {
		return err
	}

	if !a.active() {
		return fmt.Errorf("%w: upgrade analysis %s is already %s", ErrConflict, analysisID, a.Status)
	}

	a.Status = upgradeStatusStopped

	return nil
}

func (b *InMemoryBackend) deleteJobUpgradeAnalysesLocked(jobName string) {
	for _, a := range b.jobUpgradeAnalyses.All() {
		if a.JobName == jobName {
			b.jobUpgradeAnalyses.Delete(a.AnalysisID)
		}
	}
}
