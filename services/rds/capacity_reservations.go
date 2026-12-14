package rds

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	endDateUnlimited  = "unlimited"
	endDateLimited    = "limited"
	capStateActive    = "active"
	capStateExpired   = "expired"
	capStateCancelled = "cancelled"
	capStateScheduled = "scheduled"

	capIDPrefix            = "dbcr-"
	maxCapNameLen          = 63
	maxCapNameHyphenGroups = 16
	minCommitSeconds       = 1209600
	minCommitSecondsX      = 7257600
	maxCommitSeconds       = 315576000
	minStartDays           = 5
	maxStartDays           = 120
)

var capNameRegex = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// DBCapacityReservation reserves instance capacity in availability zones.
type DBCapacityReservation struct {
	CreateDate        time.Time `json:"createDate"`
	StartDate         time.Time `json:"startDate,omitzero"`
	EndDate           time.Time `json:"endDate,omitzero"`
	CommitmentEnd     time.Time `json:"commitmentEnd,omitzero"`
	Identifier        string    `json:"identifier"`
	Arn               string    `json:"arn"`
	Name              string    `json:"name"`
	InstanceClass     string    `json:"instanceClass"`
	Engine            string    `json:"engine"`
	LicenseModel      string    `json:"licenseModel,omitempty"`
	State             string    `json:"state"`
	AvailabilityZones []string  `json:"availabilityZones"`
	Available         []int     `json:"-"`
	CapacityPerAZ     int       `json:"capacityPerAz"`
}

// CreateDBCapacityReservationInput carries CreateDBCapacityReservation parameters.
type CreateDBCapacityReservationInput struct {
	StartDate          time.Time
	EndDate            time.Time
	Name               string
	InstanceClass      string
	Engine             string
	LicenseModel       string
	AvailabilityZones  []string
	CapacityPerAZ      int
	CommitmentDuration int64
}

// ModifyDBCapacityReservationInput carries ModifyDBCapacityReservation parameters.
type ModifyDBCapacityReservationInput struct {
	EndDate       time.Time
	Identifier    string
	EndDateType   string
	CapacityPerAZ int
}

func capacityKey(v *DBCapacityReservation) string { return v.Identifier }

func validateCapacityName(name string) error {
	if name == "" || len(name) > maxCapNameLen || !capNameRegex.MatchString(name) ||
		strings.HasSuffix(name, "-") || strings.Contains(name, "--") ||
		strings.Count(name, "-") >= maxCapNameHyphenGroups || strings.HasPrefix(name, capIDPrefix) {
		return fmt.Errorf("%w: DBCapacityReservationName %q is invalid", ErrInvalidParameter, name)
	}

	return nil
}

func licenseModelAllowed(engine string) bool {
	switch {
	case engine == "sqlserver-ee", engine == "sqlserver-se", engine == "sqlserver-dev",
		strings.HasPrefix(engine, "oracle"), engine == "db2-se", engine == "db2-ae":
		return true
	}

	return false
}

func validateCapacityCommitment(in CreateDBCapacityReservationInput, now time.Time) error {
	hasStart := !in.StartDate.IsZero()
	if hasStart != (in.CommitmentDuration > 0) {
		return fmt.Errorf(
			"%w: StartDate and CommitmentDuration must be specified together",
			ErrInvalidParameterCombination,
		)
	}
	if !hasStart {
		return nil
	}
	minCommit := int64(minCommitSeconds)
	if strings.HasPrefix(in.InstanceClass, "db.x") {
		minCommit = minCommitSecondsX
	}
	if in.CommitmentDuration < minCommit || in.CommitmentDuration >= maxCommitSeconds {
		return fmt.Errorf("%w: CommitmentDuration must be at least %d and less than %d seconds",
			ErrInvalidParameter, minCommit, maxCommitSeconds)
	}
	if in.StartDate.Before(now.AddDate(0, 0, minStartDays)) || in.StartDate.After(now.AddDate(0, 0, maxStartDays)) {
		return fmt.Errorf(
			"%w: StartDate must be %d to %d days in the future",
			ErrInvalidParameter,
			minStartDays,
			maxStartDays,
		)
	}
	if !in.EndDate.IsZero() && in.EndDate.Before(in.StartDate.Add(time.Duration(in.CommitmentDuration)*time.Second)) {
		return fmt.Errorf("%w: EndDate must not precede the end of the commitment", ErrInvalidParameter)
	}

	return nil
}

func validateCreateCapacity(in CreateDBCapacityReservationInput, now time.Time) error {
	if err := validateCapacityName(in.Name); err != nil {
		return err
	}
	if in.InstanceClass == "" || in.Engine == "" {
		return fmt.Errorf("%w: DBInstanceClass and Engine are required", ErrInvalidParameter)
	}
	if len(in.AvailabilityZones) == 0 {
		return fmt.Errorf("%w: AvailabilityZones is required", ErrInvalidParameter)
	}
	if len(slices.Compact(slices.Sorted(slices.Values(in.AvailabilityZones)))) != len(in.AvailabilityZones) {
		return fmt.Errorf("%w: AvailabilityZones must be unique", ErrInvalidParameter)
	}
	if in.CapacityPerAZ < 1 {
		return fmt.Errorf("%w: CapacityPerAvailabilityZone must be at least 1", ErrInvalidParameter)
	}
	if in.LicenseModel != "" && !licenseModelAllowed(in.Engine) {
		return fmt.Errorf(
			"%w: LicenseModel is not supported for engine %s",
			ErrDBCapacityReservationUnsupported,
			in.Engine,
		)
	}
	if !in.EndDate.IsZero() && !in.EndDate.After(now) {
		return fmt.Errorf("%w: EndDate must be in the future", ErrInvalidParameter)
	}

	return validateCapacityCommitment(in, now)
}

// CreateDBCapacityReservation creates a capacity reservation.
func (b *InMemoryBackend) CreateDBCapacityReservation(
	in CreateDBCapacityReservationInput,
) (*DBCapacityReservation, error) {
	now := time.Now().UTC()
	if err := validateCreateCapacity(in, now); err != nil {
		return nil, err
	}

	b.mu.Lock("CreateDBCapacityReservation")
	defer b.mu.Unlock()

	for _, r := range b.capacityReservations.All() {
		if idEqual(r.Name, in.Name) {
			return nil, fmt.Errorf("%w: %s", ErrDBCapacityReservationAlreadyExists, in.Name)
		}
	}
	id := awsid.New(capIDPrefix)
	r := &DBCapacityReservation{
		Identifier:        id,
		Arn:               b.rdsARN("db-capacity-reservation", id),
		Name:              in.Name,
		InstanceClass:     in.InstanceClass,
		Engine:            in.Engine,
		LicenseModel:      in.LicenseModel,
		AvailabilityZones: slices.Clone(in.AvailabilityZones),
		CapacityPerAZ:     in.CapacityPerAZ,
		CreateDate:        now,
		StartDate:         in.StartDate,
		EndDate:           in.EndDate,
		State:             capStateActive,
	}
	if in.CommitmentDuration > 0 {
		r.CommitmentEnd = in.StartDate.Add(time.Duration(in.CommitmentDuration) * time.Second)
	}
	b.capacityReservations.Put(r)

	return b.capacityViewLocked(r, now), nil
}

func capacityState(r *DBCapacityReservation, now time.Time) string {
	switch {
	case r.State == capStateCancelled:
		return capStateCancelled
	case !r.EndDate.IsZero() && !now.Before(r.EndDate):
		return capStateExpired
	case !r.StartDate.IsZero() && now.Before(r.StartDate):
		return capStateScheduled
	default:
		return capStateActive
	}
}

func (b *InMemoryBackend) capacityViewLocked(r *DBCapacityReservation, now time.Time) *DBCapacityReservation {
	cp := *r
	cp.AvailabilityZones = slices.Clone(r.AvailabilityZones)
	cp.State = capacityState(r, now)
	cp.Available = make([]int, len(r.AvailabilityZones))
	for i, az := range r.AvailabilityZones {
		used := 0
		for _, inst := range b.instances.All() {
			if idEqual(inst.AvailabilityZone, az) && idEqual(inst.DBInstanceClass, r.InstanceClass) &&
				idEqual(inst.Engine, r.Engine) {
				used++
			}
		}
		cp.Available[i] = max(r.CapacityPerAZ-used, 0)
	}

	return &cp
}

func (b *InMemoryBackend) findCapacityLocked(ref string) (*DBCapacityReservation, bool) {
	if r, ok := b.capacityReservations.Get(refID(ref)); ok {
		return r, true
	}
	for _, r := range b.capacityReservations.All() {
		if idEqual(r.Name, ref) {
			return r, true
		}
	}

	return nil, false
}

func validateModifyCapacity(in ModifyDBCapacityReservationInput) error {
	if in.CapacityPerAZ == 0 && in.EndDateType == "" && in.EndDate.IsZero() {
		return fmt.Errorf(
			"%w: specify CapacityPerAvailabilityZone, EndDateType or EndDate", ErrInvalidParameterCombination)
	}
	if in.CapacityPerAZ < 0 {
		return fmt.Errorf("%w: CapacityPerAvailabilityZone must be at least 1", ErrInvalidParameter)
	}
	if in.EndDateType != "" && in.EndDateType != endDateUnlimited && in.EndDateType != endDateLimited {
		return fmt.Errorf("%w: EndDateType must be unlimited or limited", ErrInvalidParameter)
	}
	if in.EndDateType == endDateUnlimited && !in.EndDate.IsZero() {
		return fmt.Errorf("%w: EndDate cannot be combined with EndDateType unlimited", ErrInvalidParameterCombination)
	}
	if in.EndDateType == endDateLimited && in.EndDate.IsZero() {
		return fmt.Errorf("%w: EndDate is required with EndDateType limited", ErrInvalidParameterCombination)
	}

	return nil
}

// ModifyDBCapacityReservation changes capacity or end date of an active reservation.
func (b *InMemoryBackend) ModifyDBCapacityReservation(
	in ModifyDBCapacityReservationInput,
) (*DBCapacityReservation, error) {
	if err := validateModifyCapacity(in); err != nil {
		return nil, err
	}
	now := time.Now().UTC()

	b.mu.Lock("ModifyDBCapacityReservation")
	defer b.mu.Unlock()

	r, ok := b.findCapacityLocked(in.Identifier)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDBCapacityReservationNotFound, in.Identifier)
	}
	if st := capacityState(r, now); st != capStateActive {
		return nil, fmt.Errorf("%w: reservation %s is %s", ErrInvalidDBCapacityReservationState, in.Identifier, st)
	}
	if !in.EndDate.IsZero() {
		if !in.EndDate.After(now) || in.EndDate.Before(r.CommitmentEnd) {
			return nil, fmt.Errorf(
				"%w: EndDate must be in the future and not before the commitment end",
				ErrInvalidParameter,
			)
		}
		r.EndDate = in.EndDate
	}
	if in.EndDateType == endDateUnlimited {
		r.EndDate = time.Time{}
	}
	if in.CapacityPerAZ > 0 {
		r.CapacityPerAZ = in.CapacityPerAZ
	}

	return b.capacityViewLocked(r, now), nil
}

// CancelDBCapacityReservation cancels a reservation that has no running commitment.
func (b *InMemoryBackend) CancelDBCapacityReservation(ref string) (*DBCapacityReservation, error) {
	now := time.Now().UTC()

	b.mu.Lock("CancelDBCapacityReservation")
	defer b.mu.Unlock()

	r, ok := b.findCapacityLocked(ref)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrDBCapacityReservationNotFound, ref)
	}
	st := capacityState(r, now)
	if st == capStateExpired || st == capStateCancelled {
		return nil, fmt.Errorf("%w: reservation %s is %s", ErrInvalidDBCapacityReservationState, ref, st)
	}
	if now.Before(r.CommitmentEnd) && st == capStateActive {
		return nil, fmt.Errorf("%w: reservation %s is under commitment until %s",
			ErrInvalidDBCapacityReservationState, ref, rfc(r.CommitmentEnd))
	}
	r.State = capStateCancelled

	return b.capacityViewLocked(r, now), nil
}

func capacityMatches(r *DBCapacityReservation, filters map[string][]string) bool {
	for name, vals := range filters {
		var ok bool
		switch name {
		case "db-capacity-reservation-name":
			ok = slices.ContainsFunc(vals, func(v string) bool { return idEqual(v, r.Name) })
		case "state":
			ok = slices.Contains(vals, r.State)
		case "engine":
			ok = slices.ContainsFunc(vals, func(v string) bool { return idEqual(v, r.Engine) })
		case "db-instance-class":
			ok = slices.Contains(vals, r.InstanceClass)
		case "availability-zone":
			ok = slices.ContainsFunc(r.AvailabilityZones, func(az string) bool { return slices.Contains(vals, az) })
		}
		if !ok {
			return false
		}
	}

	return true
}

// DescribeDBCapacityReservations lists capacity reservations.
func (b *InMemoryBackend) DescribeDBCapacityReservations(
	ref string, filters map[string][]string,
) ([]DBCapacityReservation, error) {
	if err := checkFilterNames(filters, "db-capacity-reservation-name", "state", "engine",
		"db-instance-class", "availability-zone"); err != nil {
		return nil, err
	}
	now := time.Now().UTC()

	b.mu.RLock("DescribeDBCapacityReservations")
	defer b.mu.RUnlock()

	out := make([]DBCapacityReservation, 0)
	for _, r := range b.capacityReservations.All() {
		if ref != "" && r.Identifier != refID(ref) && !idEqual(r.Name, ref) {
			continue
		}
		if v := b.capacityViewLocked(r, now); capacityMatches(v, filters) {
			out = append(out, *v)
		}
	}
	if ref != "" && len(out) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrDBCapacityReservationNotFound, ref)
	}

	return out, nil
}
