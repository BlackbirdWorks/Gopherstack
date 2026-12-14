package sagemaker

import (
	"context"
	"slices"
)

const (
	resourceAssociationPending  = "Pending"
	resourceAssociationActive   = "Active"
	resourceAssociationDeleting = "Deleting"
)

// ResourceAssociation links a training plan to a resource type that may use its capacity.
type ResourceAssociation struct {
	Status         string `json:"Status"`
	TargetResource string `json:"TargetResource"`
}

func associationsFor(targets []string, status string) []ResourceAssociation {
	out := make([]ResourceAssociation, 0, len(targets))
	for _, t := range targets {
		out = append(out, ResourceAssociation{TargetResource: t, Status: status})
	}

	return out
}

func validSageMakerResourceName(name string) bool {
	switch name {
	case resourceNameTrainingJob, resourceNameHyperpodCluster, resourceNameEndpoint, "studio-apps":
		return true
	}

	return false
}

// UpdateTrainingPlanResult is the outcome of UpdateTrainingPlan.
type UpdateTrainingPlanResult struct {
	Status               string
	TrainingPlanArn      string
	TargetResources      []string
	ResourceAssociations []ResourceAssociation
}

// UpdateTrainingPlan adds or removes exactly one target resource of a Scheduled or Active plan.
func (b *InMemoryBackend) UpdateTrainingPlan(
	ctx context.Context,
	planARN string,
	targets []string,
) (*UpdateTrainingPlanResult, error) {
	for _, t := range targets {
		if !validSageMakerResourceName(t) {
			return nil, validationErr("unsupported target resource %q", t)
		}
	}

	if len(targets) == 0 || len(slices.Compact(slices.Sorted(slices.Values(targets)))) != len(targets) {
		return nil, validationErr("TargetResources must be a non-empty list without duplicates")
	}

	region := getRegion(ctx, b.region)

	b.mu.Lock("UpdateTrainingPlan")
	defer b.mu.Unlock()

	plan, ok := b.findTrainingPlanByARN(region, planARN)
	if !ok {
		return nil, resourceNotFound("training plan", planARN)
	}

	if plan.Status != trainingPlanStatusScheduled && plan.Status != statusActive {
		return nil, validationErr(
			"training plan %q is %s; it must be Scheduled or Active",
			plan.TrainingPlanName,
			plan.Status,
		)
	}

	if plan.TotalUltraServerCount > 0 {
		return nil, validationErr("the target resources of an UltraServer plan can't be changed")
	}

	if err := b.applyTargetChangeLocked(region, plan, targets); err != nil {
		return nil, err
	}

	return &UpdateTrainingPlanResult{
		Status:               plan.Status,
		TrainingPlanArn:      plan.TrainingPlanArn,
		TargetResources:      slices.Clone(plan.TargetResources),
		ResourceAssociations: slices.Clone(plan.ResourceAssociations),
	}, nil
}

func (b *InMemoryBackend) applyTargetChangeLocked(region string, plan *TrainingPlan, targets []string) error {
	if len(plan.ResourceAssociations) == 0 {
		plan.ResourceAssociations = associationsFor(plan.TargetResources, resourceAssociationActive)
	}

	current := slices.Clone(plan.TargetResources)
	added, removed := diffTargets(current, targets)

	if len(added)+len(removed) != 1 {
		return validationErr("TargetResources must differ from the plan's current list by exactly one resource")
	}

	name := plan.TrainingPlanName

	if len(removed) == 1 {
		if removed[0] == plan.ResourceAssociations[0].TargetResource {
			return validationErr("can't remove %q, the target resource the plan was bought for", removed[0])
		}

		b.markAssociationLocked(
			region,
			plan,
			removed[0],
			resourceAssociationDeleting,
			func(t *TrainingPlan, res string) {
				t.ResourceAssociations = slices.DeleteFunc(t.ResourceAssociations, func(a ResourceAssociation) bool {
					return a.TargetResource == res
				})
			},
		)
	} else {
		plan.ResourceAssociations = append(plan.ResourceAssociations, ResourceAssociation{
			TargetResource: added[0], Status: resourceAssociationPending,
		})
		b.settleAssociationLocked(region, name, added[0])
	}

	plan.TargetResources = slices.Clone(targets)

	return nil
}

func diffTargets(current, wanted []string) ([]string, []string) {
	var added, removed []string

	for _, t := range wanted {
		if !slices.Contains(current, t) {
			added = append(added, t)
		}
	}

	for _, t := range current {
		if !slices.Contains(wanted, t) {
			removed = append(removed, t)
		}
	}

	return added, removed
}

func (b *InMemoryBackend) trainingPlanByNameLocked(region, name string) (*TrainingPlan, bool) {
	return b.trainingPlansStore(region).Get(name)
}

func (b *InMemoryBackend) settleAssociationLocked(region, planName, resource string) {
	b.advanceLocked("TrainingPlan.association", func() {
		plan, ok := b.trainingPlanByNameLocked(region, planName)
		if !ok {
			return
		}

		for i := range plan.ResourceAssociations {
			a := &plan.ResourceAssociations[i]
			if a.TargetResource == resource && a.Status == resourceAssociationPending {
				a.Status = resourceAssociationActive
			}
		}
	})
}

func (b *InMemoryBackend) markAssociationLocked(
	region string, plan *TrainingPlan, resource, status string, finish func(*TrainingPlan, string),
) {
	for i := range plan.ResourceAssociations {
		if plan.ResourceAssociations[i].TargetResource == resource {
			plan.ResourceAssociations[i].Status = status
		}
	}

	name := plan.TrainingPlanName

	b.advanceLocked("TrainingPlan.association", func() {
		if cur, ok := b.trainingPlanByNameLocked(region, name); ok {
			finish(cur, resource)
		}
	})
}
