package marketplacemetering

import (
	"context"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
)

var tagTextPattern = regexp.MustCompile(`^[a-zA-Z0-9+ \-=._:\\/@]+$`)

// MeterUsageInput is the MeterUsage request.
type MeterUsageInput struct {
	Timestamp              *awstime.EpochTime `json:"Timestamp,omitempty"`
	UsageQuantity          *int32             `json:"UsageQuantity,omitempty"`
	UsageQuantityAsDecimal *string            `json:"UsageQuantityAsDecimal,omitempty"`
	DryRun                 *bool              `json:"DryRun,omitempty"`
	ProductCode            string             `json:"ProductCode"`
	UsageDimension         string             `json:"UsageDimension"`
	ClientToken            string             `json:"ClientToken,omitempty"`
	UsageAllocations       []UsageAllocation  `json:"UsageAllocations,omitempty"`
}

// MeterUsageOutput is the MeterUsage response.
type MeterUsageOutput struct {
	MeteringRecordID string `json:"MeteringRecordId,omitempty"`
}

// BatchMeterUsageInput is the BatchMeterUsage request.
type BatchMeterUsageInput struct {
	ProductCode  string        `json:"ProductCode"`
	UsageRecords []UsageRecord `json:"UsageRecords"`
}

// BatchMeterUsageOutput is the BatchMeterUsage response.
type BatchMeterUsageOutput struct {
	Results            []UsageRecordResult `json:"Results"`
	UnprocessedRecords []UsageRecord       `json:"UnprocessedRecords"`
}

func validateTag(t Tag) error {
	if t.Key == "" || len(t.Key) > maxTagKeyLen || !tagTextPattern.MatchString(t.Key) ||
		t.Value == "" || len(t.Value) > maxTagValueLen || !tagTextPattern.MatchString(t.Value) {
		return fail(ErrInvalidTag, "tag %q=%q is not valid", t.Key, t.Value)
	}

	return nil
}

func tagSetKey(tags []Tag) string {
	parts := make([]string, 0, len(tags))
	for _, t := range tags {
		parts = append(parts, t.Key+"="+t.Value)
	}

	slices.Sort(parts)

	return strings.Join(parts, "&")
}

// resolveQuantity merges the whole-number and decimal quantity fields; asDecimal reports which one was sent.
func resolveQuantity(whole *int32, dec *string, field string) (Decimal, bool, error) {
	switch {
	case whole != nil && dec != nil:
		return "", false, fail(ErrValidation, "%s and %sAsDecimal can't both be specified", field, field)
	case dec != nil:
		q, ok := parseDecimal(*dec)
		if !ok {
			return "", true, fail(ErrValidation, "%sAsDecimal must be a non-negative decimal number", field)
		}

		return q, true, nil
	case whole != nil:
		if *whole < 0 {
			return "", false, fail(ErrValidation, "%s must not be negative", field)
		}

		return decimalOfInt(*whole), false, nil
	}

	return "0", false, nil
}

// allocationQuantity returns the amount of one allocation, which must use the quantity kind of its request.
func allocationQuantity(a *UsageAllocation, asDecimal bool) (*big.Rat, error) {
	if (a.AllocatedUsageQuantity == nil) == (a.AllocatedUsageQuantityAsDecimal == nil) {
		return nil, fail(
			ErrInvalidUsageAllocations,
			"each usage allocation must specify exactly one of AllocatedUsageQuantity or AllocatedUsageQuantityAsDecimal",
		)
	}

	if asDecimal != (a.AllocatedUsageQuantityAsDecimal != nil) {
		return nil, fail(
			ErrInvalidUsageAllocations,
			"allocations must use AllocatedUsageQuantityAsDecimal with a decimal quantity and AllocatedUsageQuantity otherwise",
		)
	}

	if a.AllocatedUsageQuantity != nil {
		if *a.AllocatedUsageQuantity < 0 {
			return nil, fail(ErrInvalidUsageAllocations, "AllocatedUsageQuantity must not be negative")
		}

		return decimalOfInt(*a.AllocatedUsageQuantity).rat(), nil
	}

	q, ok := parseDecimal(*a.AllocatedUsageQuantityAsDecimal)
	if !ok {
		return nil, fail(ErrValidation, "AllocatedUsageQuantityAsDecimal must be a non-negative decimal number")
	}

	return q.rat(), nil
}

// allocationTotal sums the allocations after checking that each one has a valid amount of the right kind.
func allocationTotal(allocs []UsageAllocation, asDecimal bool) (*big.Rat, error) {
	sum := new(big.Rat)

	for i := range allocs {
		q, err := allocationQuantity(&allocs[i], asDecimal)
		if err != nil {
			return nil, err
		}

		sum.Add(sum, q)
	}

	return sum, nil
}

// validateAllocations checks that allocations add up to quantity and carry unique, valid tag sets.
func validateAllocations(allocs []UsageAllocation, quantity Decimal, asDecimal bool) error {
	if len(allocs) == 0 {
		return nil
	}

	if len(allocs) > maxAllocations {
		return fail(ErrInvalidUsageAllocations, "at most %d usage allocations are allowed", maxAllocations)
	}

	sum, err := allocationTotal(allocs, asDecimal)
	if err != nil {
		return err
	}

	seen := map[string]bool{}

	for _, a := range allocs {
		if len(a.Tags) > maxAllocationTags {
			return fail(ErrInvalidTag, "a usage allocation can have at most %d tags", maxAllocationTags)
		}

		for _, t := range a.Tags {
			if err = validateTag(t); err != nil {
				return err
			}
		}

		key := tagSetKey(a.Tags)
		if seen[key] {
			return fail(ErrInvalidUsageAllocations, "each usage allocation must have a unique set of tags")
		}

		seen[key] = true
	}

	if sum.Cmp(quantity.rat()) != 0 {
		return fail(
			ErrInvalidUsageAllocations,
			"the usage allocations do not add up to the usage quantity %s",
			quantity,
		)
	}

	return nil
}

func (b *InMemoryBackend) checkWindow(ts time.Time) error {
	now := b.now()
	if ts.Before(now.Add(-meterPastWindow)) || ts.After(now.Add(meterFutureWindow)) {
		return fail(ErrTimestampOutOfBounds,
			"Timestamp must be within the past %s and the next %s", meterPastWindow, meterFutureWindow)
	}

	return nil
}

func (p *Product) hasDimension(name string) bool {
	if !p.Declared || len(p.Dimensions) == 0 {
		return true
	}

	return slices.ContainsFunc(p.Dimensions, func(d Dimension) bool { return d.Name == name })
}

func validDimension(name string) bool { return name != "" && len(name) <= maxDimensionLen }

// validateMeterUsage checks the request without touching state and returns the effective quantity.
func validateMeterUsage(in *MeterUsageInput) (Decimal, error) {
	if !validProductCode(in.ProductCode) {
		return "", fail(ErrInvalidProductCode, "ProductCode is not valid")
	}

	if !validDimension(in.UsageDimension) {
		return "", fail(ErrInvalidUsageDimension, "UsageDimension must be 1-%d characters", maxDimensionLen)
	}

	if in.Timestamp == nil || in.Timestamp.IsZero() {
		return "", fail(ErrValidation, "Timestamp is required")
	}

	quantity, asDecimal, err := resolveQuantity(in.UsageQuantity, in.UsageQuantityAsDecimal, "UsageQuantity")
	if err != nil {
		return "", err
	}

	return quantity, validateAllocations(in.UsageAllocations, quantity, asDecimal)
}

// checkEntitledLocked verifies the dimension and, for declared products, the caller's subscription.
func (b *InMemoryBackend) checkEntitledLocked(in *MeterUsageInput, account string) error {
	p, ok := b.products.Get(in.ProductCode)
	if !ok {
		return nil
	}

	if !p.hasDimension(in.UsageDimension) {
		return fail(ErrInvalidUsageDimension, "dimension %q is not defined for the product", in.UsageDimension)
	}

	if _, subscribed := b.subscriptionLocked(in.ProductCode, account, ""); p.Declared && !subscribed {
		return fail(ErrCustomerNotEntitled, "account %s is not subscribed to the product", account)
	}

	return nil
}

// MeterUsage records hourly usage of one dimension for the calling account's product subscription.
// The timestamp is rounded down to the hour (API_MeterUsage): a repeat of the same (product, customer, dimension, hour)
// with the same quantity returns the original record; with another quantity it fails with DuplicateRequestException.
func (b *InMemoryBackend) MeterUsage(ctx context.Context, in *MeterUsageInput) (*MeterUsageOutput, error) {
	quantity, err := validateMeterUsage(in)
	if err != nil {
		return nil, err
	}

	account := b.callerAccount(ctx)

	b.mu.Lock("MeterUsage")
	defer b.mu.Unlock()

	if err = b.checkWindow(in.Timestamp.Time); err != nil {
		return nil, err
	}

	if err = b.checkEntitledLocked(in, account); err != nil {
		return nil, err
	}

	customer := customerID(in.ProductCode, account)
	if s, ok := b.subscriptionLocked(in.ProductCode, account, ""); ok {
		customer = s.CustomerIdentifier
	}

	key := usageDedupKey(in.ProductCode, customer, in.UsageDimension, meterUsageSlot(in.Timestamp.Time))
	if old, dup := b.usage.Get(key); dup {
		if old.Quantity != quantity {
			return nil, fail(ErrDuplicateRequest,
				"usage for this dimension and timestamp was already metered with quantity %s", old.Quantity)
		}

		return &MeterUsageOutput{MeteringRecordID: old.ID}, nil
	}

	if in.DryRun != nil && *in.DryRun {
		return nil, fail(ErrDryRunOperation, "Request would have succeeded, but DryRun flag is set")
	}

	b.productLocked(in.ProductCode)

	rec := &StoredUsage{
		ID: awsid.NewN("", recordIDLen), ProductCode: in.ProductCode, CustomerIdentifier: customer,
		CustomerAWSAccountID: account, Dimension: in.UsageDimension, Quantity: quantity,
		Timestamp: *in.Timestamp, RecordedAt: awstime.NewEpochTime(b.now()), Operation: opMeterUsage,
		Allocations: slices.Clone(in.UsageAllocations),
	}
	b.usage.Put(rec)

	return &MeterUsageOutput{MeteringRecordID: rec.ID}, nil
}

// BatchMeterUsage meters up to 25 customer records of one product, or of the products behind their LicenseArn
// values; rejected records come back unprocessed.
func (b *InMemoryBackend) BatchMeterUsage(in *BatchMeterUsageInput) (*BatchMeterUsageOutput, error) {
	licensed := hasLicenseRecords(in.UsageRecords)
	if !licensed && !validProductCode(in.ProductCode) {
		return nil, fail(ErrInvalidProductCode, "ProductCode is required and must be valid")
	}

	if len(in.UsageRecords) == 0 || len(in.UsageRecords) > maxBatchRecords {
		return nil, fail(ErrValidation, "UsageRecords must hold between 1 and %d records", maxBatchRecords)
	}

	for i := range in.UsageRecords {
		r := &in.UsageRecords[i]
		if r.CustomerIdentifier == "" && r.CustomerAWSAccountID == "" && r.LicenseArn == "" {
			return nil, fail(ErrInvalidCustomerIdentifier, "record %d names no customer", i)
		}

		if r.LicenseArn == "" && !validProductCode(in.ProductCode) {
			return nil, fail(ErrInvalidProductCode, "record %d has no LicenseArn and the request has no ProductCode", i)
		}

		if err := checkRecordQuantity(r); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("BatchMeterUsage")
	defer b.mu.Unlock()

	resolved, err := b.resolveBatchLocked(in)
	if err != nil {
		return nil, err
	}

	out := &BatchMeterUsageOutput{Results: []UsageRecordResult{}, UnprocessedRecords: []UsageRecord{}}

	for i, r := range in.UsageRecords {
		res, ok := b.meterRecordLocked(resolved[i].product, resolved[i].record)
		if !ok {
			out.UnprocessedRecords = append(out.UnprocessedRecords, r)

			continue
		}

		orig := r
		res.UsageRecord = &orig
		out.Results = append(out.Results, res)
	}

	return out, nil
}

// checkRecordQuantity applies the checks that fail the whole BatchMeterUsage request: both quantity kinds, a
// malformed decimal, and allocations of the wrong kind. A negative whole quantity leaves the record unprocessed.
func checkRecordQuantity(r *UsageRecord) error {
	if r.Quantity != nil && *r.Quantity < 0 && r.QuantityAsDecimal == nil {
		return nil
	}

	_, asDecimal, err := resolveQuantity(r.Quantity, r.QuantityAsDecimal, "Quantity")
	if err != nil {
		return err
	}

	_, err = allocationTotal(r.UsageAllocations, asDecimal)

	return err
}

type batchTarget struct {
	product string
	record  UsageRecord
}

// resolveBatchLocked binds each record to its product, validating every LicenseArn before any record is stored.
func (b *InMemoryBackend) resolveBatchLocked(in *BatchMeterUsageInput) ([]batchTarget, error) {
	out := make([]batchTarget, len(in.UsageRecords))

	for i := range in.UsageRecords {
		r := in.UsageRecords[i]
		out[i] = batchTarget{product: in.ProductCode, record: r}

		if r.LicenseArn == "" {
			continue
		}

		l, err := b.licenseForLocked(in.ProductCode, &r)
		if err != nil {
			return nil, err
		}

		r.CustomerAWSAccountID, r.CustomerIdentifier = l.CustomerAWSAccountID, ""
		out[i] = batchTarget{product: l.ProductCode, record: r}
	}

	return out, nil
}

// batchDuplicateLocked finds a stored record for the same second, or a MeterUsage record for the same hour.
func (b *InMemoryBackend) batchDuplicateLocked(productCode, customer string, r *UsageRecord) (*StoredUsage, bool) {
	if old, dup := b.usage.Get(usageDedupKey(productCode, customer, r.Dimension, r.Timestamp.Unix())); dup {
		return old, true
	}

	hourKey := usageDedupKey(productCode, customer, r.Dimension, meterUsageSlot(r.Timestamp.Time))
	if old, dup := b.usage.Get(hourKey); dup && old.Operation == opMeterUsage {
		return old, true
	}

	return nil, false
}

// meterRecordLocked returns false when the record cannot be processed and must be returned to the caller.
func (b *InMemoryBackend) meterRecordLocked(productCode string, r UsageRecord) (UsageRecordResult, bool) {
	rec := r

	quantity, asDecimal, err := resolveQuantity(r.Quantity, r.QuantityAsDecimal, "Quantity")
	if err != nil || !validDimension(r.Dimension) || r.Timestamp == nil || r.Timestamp.IsZero() ||
		b.checkWindow(r.Timestamp.Time) != nil || validateAllocations(r.UsageAllocations, quantity, asDecimal) != nil {
		return UsageRecordResult{}, false
	}

	p := b.productLocked(productCode)
	if !p.hasDimension(r.Dimension) {
		return UsageRecordResult{}, false
	}

	sub, subscribed := b.subscriptionLocked(productCode, r.CustomerAWSAccountID, r.CustomerIdentifier)
	if p.Declared && !subscribed {
		return UsageRecordResult{UsageRecord: &rec, Status: statusNotSubscribed}, true
	}

	customer, account := r.CustomerIdentifier, r.CustomerAWSAccountID

	if subscribed {
		customer, account = sub.CustomerIdentifier, sub.CustomerAWSAccountID
	} else if customer == "" {
		customer = customerID(productCode, account)
	}

	if old, dup := b.batchDuplicateLocked(productCode, customer, &r); dup {
		return UsageRecordResult{UsageRecord: &rec, MeteringRecordID: old.ID, Status: statusDuplicate}, true
	}

	stored := &StoredUsage{
		ID: awsid.NewN("", recordIDLen), ProductCode: productCode, CustomerIdentifier: customer,
		CustomerAWSAccountID: account, Dimension: r.Dimension, Quantity: quantity, Timestamp: *r.Timestamp,
		RecordedAt: awstime.NewEpochTime(b.now()), Operation: opBatchMeterUsage,
		Allocations: slices.Clone(r.UsageAllocations),
	}
	b.usage.Put(stored)

	return UsageRecordResult{UsageRecord: &rec, MeteringRecordID: stored.ID, Status: statusSuccess}, true
}

// UsageRecords returns the metering records stored for a product, oldest first.
func (b *InMemoryBackend) UsageRecords(productCode string) []StoredUsage {
	b.mu.RLock("UsageRecords")
	defer b.mu.RUnlock()

	var out []StoredUsage

	for _, u := range b.usage.All() {
		if u.ProductCode == productCode {
			out = append(out, *u)
		}
	}

	slices.SortFunc(out, func(a, c StoredUsage) int {
		if d := a.Timestamp.Compare(c.Timestamp.Time); d != 0 {
			return d
		}

		return strings.Compare(a.ID, c.ID)
	})

	return out
}
