package acm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"slices"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const maxIdentifiers = 100

func decodeInventoryInput(body []byte, in any) error {
	if err := json.Unmarshal(body, in, jsonx.V1()); err != nil {
		return ErrInvalidParameter
	}

	return nil
}

func epochOrNil(t time.Time) *float64 {
	if t.IsZero() {
		return nil
	}

	e := awstime.Epoch(t)

	return &e
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

// ---- configuration ----

type accountScopeWire struct {
	Mode                  string   `json:"Mode"`
	AccountIDs            []string `json:"AccountIds,omitempty"`
	OrganizationalUnitIDs []string `json:"OrganizationalUnitIds,omitempty"`
}

type regionalScopeWire struct {
	Mode    string   `json:"Mode"`
	Regions []string `json:"Regions,omitempty"`
}

type expiryNotificationWire struct {
	Enabled      *bool   `json:"Enabled,omitempty"`
	LeadTimeDays *int32  `json:"LeadTimeDays,omitempty"`
	TopicArn     *string `json:"TopicArn,omitempty"`
	Channel      string  `json:"Channel,omitempty"`
	Frequency    string  `json:"Frequency,omitempty"`
}

type lifecycleWire struct {
	Status string `json:"Status"`
}

type reasonWire struct {
	Code    string `json:"Code"`
	Message string `json:"Message,omitempty"`
}

type lifecycleConfigWire struct {
	Reason             *reasonWire `json:"ProvisioningStatusReason,omitempty"`
	ProvisioningStatus string      `json:"ProvisioningStatus"`
	Status             string      `json:"Status"`
}

type scheduledChangeWire struct {
	Tier        string  `json:"Tier,omitempty"`
	EffectiveAt float64 `json:"EffectiveAt"`
}

type tierConfigWire struct {
	ScheduledChange *scheduledChangeWire `json:"ScheduledChange,omitempty"`
	Status          string               `json:"Status"`
	Tier            string               `json:"Tier"`
}

type deliveryStatusWire struct {
	UpdatedAt *float64 `json:"UpdatedAt,omitempty"`
	Message   *string  `json:"Message,omitempty"`
	Status    string   `json:"Status"`
}

type inventoryConfigWire struct {
	ExpiryNotification expiryNotificationWire `json:"ExpiryNotification"`
	TierConfig         *tierConfigWire        `json:"InventoryTierConfiguration,omitempty"`
	LastDelivery       *deliveryStatusWire    `json:"LastDeliveryStatus,omitempty"`
	Reason             *reasonWire            `json:"ProvisioningStatusReason,omitempty"`
	LifecycleMgmt      lifecycleConfigWire    `json:"LifecycleManagement"`
	HomeRegion         string                 `json:"HomeRegion"`
	ProvisioningStatus string                 `json:"ProvisioningStatus"`
	Status             string                 `json:"Status"`
	AccountScope       accountScopeWire       `json:"AccountScope"`
	RegionalScope      regionalScopeWire      `json:"RegionalScope"`
	DataRetentionDays  int32                  `json:"DataRetentionDays"`
}

func reasonOf(code string) *reasonWire {
	if code == "" {
		return nil
	}

	return &reasonWire{
		Code: code,
		Message: "The organization does not allow AWS Certificate Manager trusted access. " +
			"Enable it in AWS Organizations and repeat the call.",
	}
}

func configToWire(c *InventoryConfig, withTier bool) *inventoryConfigWire {
	w := &inventoryConfigWire{
		AccountScope: accountScopeWire{
			Mode:                  c.AccountScope.Mode,
			AccountIDs:            c.AccountScope.AccountIDs,
			OrganizationalUnitIDs: c.AccountScope.OUIDs,
		},
		DataRetentionDays: c.DataRetentionDays,
		HomeRegion:        c.HomeRegion,
		RegionalScope:     regionalScopeWire{Mode: c.RegionalScope.Mode, Regions: c.RegionalScope.Regions},
		Status:            c.Status, ProvisioningStatus: c.Provisioning, Reason: reasonOf(c.ReasonCode),
		LifecycleMgmt: lifecycleConfigWire{
			Status:             c.LifecycleStatus,
			ProvisioningStatus: c.LifecycleProv,
			Reason:             reasonOf(c.LifecycleReason),
		},
		ExpiryNotification: expiryNotificationWire{
			Enabled: &c.Expiry.Enabled, LeadTimeDays: &c.Expiry.LeadTimeDays, Channel: c.Expiry.Channel,
			Frequency: c.Expiry.Frequency, TopicArn: strOrNil(c.Expiry.TopicArn),
		},
	}

	if c.DeliveryStatus != "" {
		w.LastDelivery = &deliveryStatusWire{
			Status:    c.DeliveryStatus,
			Message:   strOrNil(c.DeliveryMessage),
			UpdatedAt: epochOrNil(c.DeliveryUpdatedAt),
		}
	}

	if withTier && c.Tier != "" {
		w.TierConfig = &tierConfigWire{Tier: c.Tier, Status: c.TierStatus}
		if c.Scheduled {
			w.TierConfig.ScheduledChange = &scheduledChangeWire{
				Tier:        c.ScheduledTier,
				EffectiveAt: awstime.Epoch(c.ScheduledAt),
			}
		}
	}

	return w
}

type inventoryConfigOutput struct {
	Configuration *inventoryConfigWire `json:"Configuration"`
}

func (h *Handler) jsonGetInventoryConfiguration(ctx context.Context, _ []byte) (any, error) {
	cfg, err := h.Backend.GetInventoryConfiguration(ctx)
	if err != nil {
		return nil, err
	}

	return &inventoryConfigOutput{Configuration: configToWire(cfg, true)}, nil
}

type putInventoryInput struct {
	AccountScope        *accountScopeWire       `json:"AccountScope"`
	RegionalScope       *regionalScopeWire      `json:"RegionalScope"`
	DataRetentionDays   *int32                  `json:"DataRetentionDays"`
	ExpiryNotification  *expiryNotificationWire `json:"ExpiryNotification"`
	LifecycleManagement *lifecycleWire          `json:"LifecycleManagement"`
	Status              string                  `json:"Status"`
	InventoryTier       string                  `json:"InventoryTier"`
}

func (h *Handler) jsonPutInventoryConfiguration(ctx context.Context, body []byte) (any, error) {
	var in putInventoryInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	if in.AccountScope == nil || in.RegionalScope == nil {
		return nil, validationErr("AccountScope and RegionalScope are required")
	}

	p := PutInventoryParams{
		AccountScope: InventoryAccountScope{
			Mode:       in.AccountScope.Mode,
			AccountIDs: in.AccountScope.AccountIDs,
			OUIDs:      in.AccountScope.OrganizationalUnitIDs,
		},
		RegionalScope:     InventoryRegionalScope{Mode: in.RegionalScope.Mode, Regions: in.RegionalScope.Regions},
		Status:            in.Status,
		DataRetentionDays: in.DataRetentionDays,
		Tier:              in.InventoryTier,
	}

	if in.LifecycleManagement != nil {
		p.Lifecycle = in.LifecycleManagement.Status
	}

	if e := in.ExpiryNotification; e != nil {
		p.Expiry = &InventoryExpiryInput{
			Enabled:      e.Enabled,
			LeadTimeDays: e.LeadTimeDays,
			Channel:      e.Channel,
			Frequency:    e.Frequency,
		}
		if e.TopicArn != nil {
			p.Expiry.TopicArn = *e.TopicArn
		}
	}

	cfg, err := h.Backend.PutInventoryConfiguration(ctx, p)
	if err != nil {
		return nil, err
	}

	return &inventoryConfigOutput{Configuration: configToWire(cfg, false)}, nil
}

// ---- insights ----

type emptyOptions struct{}

type highestSeverityOptions struct {
	GroupBy string `json:"GroupBy,omitempty"`
}

type aggregateRequestWire struct {
	ExpiryWindow           *emptyOptions           `json:"ExpiryWindow"`
	HighestFindingSeverity *highestSeverityOptions `json:"HighestFindingSeverity"`
	InUse                  *emptyOptions           `json:"InUse"`
	IssuanceType           *emptyOptions           `json:"IssuanceType"`
	KeyAlgorithm           *emptyOptions           `json:"KeyAlgorithm"`
	Region                 *emptyOptions           `json:"Region"`
}

func (a aggregateRequestWire) toRequest() (AggregateRequest, error) {
	var picked []AggregateRequest

	add := func(set bool, name string) {
		if set {
			picked = append(picked, AggregateRequest{Aggregate: name})
		}
	}

	add(a.ExpiryWindow != nil, aggExpiryWindow)
	add(a.InUse != nil, usageInUse)
	add(a.IssuanceType != nil, "ISSUANCE_TYPE")
	add(a.KeyAlgorithm != nil, sortKeyAlgoName)
	add(a.Region != nil, "REGION")

	if a.HighestFindingSeverity != nil {
		picked = append(picked, AggregateRequest{
			Aggregate: aggHighestSeverity, GroupByCertType: a.HighestFindingSeverity.GroupBy == "CERTIFICATE_TYPE",
		})

		if g := a.HighestFindingSeverity.GroupBy; g != "" && g != "CERTIFICATE_TYPE" {
			return AggregateRequest{}, validationErr("GroupBy %q is not valid", g)
		}
	}

	if len(picked) != 1 {
		return AggregateRequest{}, validationErr("Each RequestedAggregates entry must select exactly one aggregate")
	}

	return picked[0], nil
}

type insightsInput struct {
	RequestedAggregates []aggregateRequestWire `json:"RequestedAggregates"`
}

type aggregateGroupWire struct {
	MaxDays *int32 `json:"MaxDays,omitempty"`
	MinDays *int32 `json:"MinDays,omitempty"`
	Value   string `json:"Value,omitempty"`
	Count   int64  `json:"Count"`
}

type certTypeGroupWire struct {
	CertificateType  string               `json:"CertificateType"`
	Groups           []aggregateGroupWire `json:"Groups"`
	CertificateCount int64                `json:"CertificateCount"`
}

type aggregateResultWire struct {
	Groups                *[]aggregateGroupWire `json:"Groups,omitzero"`
	OtherCount            *int64                `json:"OtherCount,omitzero"`
	UpdatedAt             *float64              `json:"UpdatedAt,omitzero"`
	Aggregate             string                `json:"Aggregate"`
	Status                string                `json:"Status"`
	CertificateTypeGroups []certTypeGroupWire   `json:"CertificateTypeGroups,omitempty"`
}

type insightsOutput struct {
	UpdatedAt        *float64              `json:"UpdatedAt,omitzero"`
	Aggregates       []aggregateResultWire `json:"Aggregates"`
	CertificateCount int64                 `json:"CertificateCount"`
}

func groupsToWire(gs []AggregateGroup) []aggregateGroupWire {
	out := make([]aggregateGroupWire, 0, len(gs))
	for _, g := range gs {
		out = append(out, aggregateGroupWire{Value: g.Value, Count: g.Count, MinDays: g.MinDays, MaxDays: g.MaxDays})
	}

	return out
}

func (h *Handler) jsonGetInventoryInsights(ctx context.Context, body []byte) (any, error) {
	var in insightsInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	reqs := make([]AggregateRequest, 0, len(in.RequestedAggregates))

	for _, a := range in.RequestedAggregates {
		r, err := a.toRequest()
		if err != nil {
			return nil, err
		}

		reqs = append(reqs, r)
	}

	res, err := h.Backend.GetInventoryInsights(ctx, reqs)
	if err != nil {
		return nil, err
	}

	out := &insightsOutput{
		CertificateCount: res.CertificateCount,
		UpdatedAt:        epochOrNil(res.UpdatedAt),
		Aggregates:       []aggregateResultWire{},
	}

	for _, a := range res.Aggregates {
		w := aggregateResultWire{Aggregate: a.Aggregate, Status: a.Status, UpdatedAt: epochOrNil(a.UpdatedAt)}

		if a.Status == aggStatusComplete {
			g := groupsToWire(a.Groups)
			w.Groups = &g

			if a.OtherCount > 0 {
				w.OtherCount = new(a.OtherCount)
			}

			for _, t := range a.CertTypeGroups {
				w.CertificateTypeGroups = append(w.CertificateTypeGroups, certTypeGroupWire{
					CertificateType: t.Type, CertificateCount: t.Count, Groups: groupsToWire(t.Groups),
				})
			}
		}

		out.Aggregates = append(out.Aggregates, w)
	}

	return out, nil
}

// ---- search ----

type timeRangeWire struct {
	After  *float64 `json:"After,omitempty"`
	Before *float64 `json:"Before,omitempty"`
}

type matchPredicateWire struct {
	Match string `json:"Match,omitempty"`
	Value string `json:"Value"`
}

type relationshipPredicateWire struct {
	Relationship string `json:"Relationship,omitempty"`
	Value        string `json:"Value"`
}

type invPredicateWire struct {
	AccountID                  *string                    `json:"AccountId"`
	AcmCertificateArn          *matchPredicateWire        `json:"AcmCertificateArn"`
	Domain                     *matchPredicateWire        `json:"Domain"`
	HighestFindingSeverity     *string                    `json:"HighestFindingSeverity"`
	Identifier                 *string                    `json:"Identifier"`
	IssuanceType               *string                    `json:"IssuanceType"`
	Issuer                     *string                    `json:"Issuer"`
	IssuerWords                *string                    `json:"IssuerWords"`
	KeyAlgorithm               *string                    `json:"KeyAlgorithm"`
	MaterialType               *string                    `json:"MaterialType"`
	NotAfter                   *timeRangeWire             `json:"NotAfter"`
	PcaCertificateArn          *string                    `json:"PcaCertificateArn"`
	PcaCertificateAuthorityArn *relationshipPredicateWire `json:"PcaCertificateAuthorityArn"`
	Region                     *string                    `json:"Region"`
	RelatedResourceType        *string                    `json:"RelatedResourceType"`
	SignatureAlgorithm         *string                    `json:"SignatureAlgorithm"`
	UsageStatus                *string                    `json:"UsageStatus"`
}

type invFilterWire struct {
	And    *[]invFilterWire  `json:"And,omitempty"`
	Or     *[]invFilterWire  `json:"Or,omitempty"`
	Not    *invFilterWire    `json:"Not,omitempty"`
	Filter *invPredicateWire `json:"Filter,omitempty"`
}

func (p *invPredicateWire) toPredicate() (*InvPredicate, error) {
	var picked []*InvPredicate

	str := func(v *string, kind string) {
		if v != nil {
			picked = append(picked, &InvPredicate{Kind: kind, Value: *v})
		}
	}

	str(p.AccountID, "AccountId")
	str(p.HighestFindingSeverity, "HighestFindingSeverity")
	str(p.Identifier, "Identifier")
	str(p.IssuanceType, "IssuanceType")
	str(p.Issuer, "Issuer")
	str(p.IssuerWords, "IssuerWords")
	str(p.KeyAlgorithm, "KeyAlgorithm")
	str(p.MaterialType, "MaterialType")
	str(p.PcaCertificateArn, "PcaCertificateArn")
	str(p.Region, "Region")
	str(p.RelatedResourceType, "RelatedResourceType")
	str(p.SignatureAlgorithm, "SignatureAlgorithm")
	str(p.UsageStatus, "UsageStatus")

	if p.AcmCertificateArn != nil {
		picked = append(
			picked,
			&InvPredicate{
				Kind:  predAcmCertificateArn,
				Match: p.AcmCertificateArn.Match,
				Value: p.AcmCertificateArn.Value,
			},
		)
	}

	if p.Domain != nil {
		picked = append(picked, &InvPredicate{Kind: predDomain, Match: p.Domain.Match, Value: p.Domain.Value})
	}

	if p.PcaCertificateAuthorityArn != nil {
		picked = append(picked, &InvPredicate{
			Kind:  predPcaAuthorityArn,
			Match: p.PcaCertificateAuthorityArn.Relationship,
			Value: p.PcaCertificateAuthorityArn.Value,
		})
	}

	if p.NotAfter != nil {
		picked = append(
			picked,
			&InvPredicate{Kind: predNotAfter, After: epochPtr(p.NotAfter.After), Before: epochPtr(p.NotAfter.Before)},
		)
	}

	if len(picked) != 1 {
		return nil, validationErr("A filter predicate must set exactly one member")
	}

	return picked[0], nil
}

func (f *invFilterWire) toFilter() (*InvFilter, error) {
	set := 0

	var out InvFilter

	children := func(list *[]invFilterWire, kind string) error {
		set++
		out.Kind = kind

		for i := range *list {
			c, err := (*list)[i].toFilter()
			if err != nil {
				return err
			}

			out.Children = append(out.Children, *c)
		}

		return nil
	}

	if f.And != nil {
		if err := children(f.And, "and"); err != nil {
			return nil, err
		}
	}

	if f.Or != nil {
		if err := children(f.Or, "or"); err != nil {
			return nil, err
		}
	}

	if f.Not != nil {
		set++
		out.Kind = filterKindNot

		c, err := f.Not.toFilter()
		if err != nil {
			return nil, err
		}

		out.Children = []InvFilter{*c}
	}

	if f.Filter != nil {
		set++
		out.Kind = filterKindPred

		p, err := f.Filter.toPredicate()
		if err != nil {
			return nil, err
		}

		out.Pred = p
	}

	if set != 1 {
		return nil, validationErr("A filter statement must set exactly one of And, Or, Not, or Filter")
	}

	return &out, nil
}

type searchInventoryInput struct {
	Filter     *invFilterWire `json:"Filter"`
	MaxResults *int32         `json:"MaxResults"`
	NextToken  string         `json:"NextToken"`
	SortBy     string         `json:"SortBy"`
	SortOrder  string         `json:"SortOrder"`
}

type identityWire struct {
	Subject                  *string  `json:"Subject,omitempty"`
	Identifiers              []string `json:"Identifiers"`
	HasAdditionalIdentifiers bool     `json:"HasAdditionalIdentifiers"`
}

type validityWire struct {
	NotAfter  float64 `json:"NotAfter"`
	NotBefore float64 `json:"NotBefore"`
}

type findingCountsWire struct {
	Critical      int64 `json:"Critical"`
	High          int64 `json:"High"`
	Informational int64 `json:"Informational"`
	Low           int64 `json:"Low"`
	Medium        int64 `json:"Medium"`
}

type x509DetailsWire struct {
	KeySizeBits             *int32   `json:"KeySizeBits,omitempty"`
	SignatureAlgorithm      *string  `json:"SignatureAlgorithm,omitempty"`
	IssuanceType            string   `json:"IssuanceType"`
	Issuer                  string   `json:"Issuer"`
	KeyAlgorithm            string   `json:"KeyAlgorithm"`
	SerialNumber            string   `json:"SerialNumber"`
	SubjectAlternativeNames []string `json:"SubjectAlternativeNames"`
	NotAfter                float64  `json:"NotAfter"`
	NotBefore               float64  `json:"NotBefore"`
}

type inventoryCertWire struct {
	Identifier             string            `json:"Identifier"`
	MaterialType           string            `json:"MaterialType"`
	HighestFindingSeverity string            `json:"HighestFindingSeverity"`
	Identity               identityWire      `json:"Identity"`
	X509Details            x509DetailsWire   `json:"X509Details"`
	FindingCounts          findingCountsWire `json:"FindingCounts"`
	Validity               validityWire      `json:"Validity"`
	UsageCount             int64             `json:"UsageCount"`
	RelatedResourceCount   int64             `json:"RelatedResourceCount"`
}

func certToInventoryWire(v *InvCertView) inventoryCertWire {
	c := &v.Cert
	ids := []string{}

	for _, n := range append([]string{c.DomainName}, c.SubjectAlternativeNames...) {
		if n != "" && !slices.Contains(ids, n) {
			ids = append(ids, n)
		}
	}

	more := len(ids) > maxIdentifiers
	if more {
		ids = ids[:maxIdentifiers]
	}

	var counts findingCountsWire

	for i := range v.Findings {
		switch v.Findings[i].Severity {
		case sevCritical:
			counts.Critical++
		case sevHigh:
			counts.High++
		case sevMedium:
			counts.Medium++
		case sevLow:
			counts.Low++
		default:
			counts.Informational++
		}
	}

	x := x509DetailsWire{
		IssuanceType: certIssuance(
			c,
		), Issuer: c.Issuer, KeyAlgorithm: InventoryKeyAlgorithm(c.KeyAlgorithm), SerialNumber: c.Serial,
		SubjectAlternativeNames: append([]string{}, c.SubjectAlternativeNames...), NotAfter: awstime.Epoch(c.NotAfter),
		NotBefore: awstime.Epoch(c.NotBefore), SignatureAlgorithm: strOrNil(c.SignatureAlgorithm),
	}

	if bits := InventoryKeySize(c.KeyAlgorithm); bits > 0 {
		x.KeySizeBits = &bits
	}

	return inventoryCertWire{
		Identifier: c.ARN, MaterialType: materialX509, UsageCount: int64(len(c.InUseBy)),
		Identity: identityWire{
			Identifiers:              ids,
			HasAdditionalIdentifiers: more,
			Subject:                  strOrNil(c.Subject),
		},
		Validity: validityWire{
			NotAfter:  awstime.Epoch(c.NotAfter),
			NotBefore: awstime.Epoch(c.NotBefore),
		},
		FindingCounts:          counts,
		HighestFindingSeverity: v.Highest, RelatedResourceCount: int64(v.RelatedCount), X509Details: x,
	}
}

type searchInventoryOutput struct {
	NextToken          *string             `json:"NextToken,omitempty"`
	TotalCountRelation string              `json:"TotalCountRelation"`
	Certificates       []inventoryCertWire `json:"Certificates"`
	TotalCount         int64               `json:"TotalCount"`
}

func bindingOf(parts ...any) string {
	raw, _ := json.Marshal(parts, jsonx.V1())
	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:])
}

func (h *Handler) jsonSearchInventory(ctx context.Context, body []byte) (any, error) {
	var in searchInventoryInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	p := SearchInventoryParams{
		SortBy:    in.SortBy,
		SortOrder: in.SortOrder,
		NextToken: in.NextToken,
		Binding:   bindingOf("search", in.Filter, in.SortBy, in.SortOrder),
	}
	if in.MaxResults != nil {
		p.MaxResults = int(*in.MaxResults)
		if p.MaxResults == 0 {
			return nil, validationErr("MaxResults must be between 1 and %d", inventoryMaxPageSize)
		}
	}

	if in.Filter != nil {
		f, err := in.Filter.toFilter()
		if err != nil {
			return nil, err
		}

		p.Filter = f
	}

	pg, total, err := h.Backend.SearchInventory(ctx, p)
	if err != nil {
		return nil, err
	}

	out := &searchInventoryOutput{
		Certificates:       make([]inventoryCertWire, 0, len(pg.Data)),
		TotalCount:         int64(total),
		TotalCountRelation: countExact,
		NextToken:          strOrNil(pg.Next),
	}
	for _, v := range pg.Data {
		out.Certificates = append(out.Certificates, certToInventoryWire(v))
	}

	return out, nil
}

// ---- findings, related resources, usages ----

type listInventoryInput struct {
	MaxResults            *int32 `json:"MaxResults"`
	CertificateIdentifier string `json:"CertificateIdentifier"`
	NextToken             string `json:"NextToken"`
	Severity              string `json:"Severity"`
}

func (in *listInventoryInput) limit() (int, error) {
	if in.CertificateIdentifier == "" {
		return 0, validationErr("CertificateIdentifier is required")
	}

	if in.MaxResults == nil {
		return 0, nil
	}

	if *in.MaxResults < 1 {
		return 0, validationErr("MaxResults must be between 1 and %d", inventoryMaxPageSize)
	}

	return int(*in.MaxResults), nil
}

type seriesWire struct {
	AccountID      string `json:"AccountId"`
	CertificateArn string `json:"CertificateArn"`
	Region         string `json:"Region"`
}

type findingScopeWire struct {
	Series seriesWire `json:"Series"`
}

type findingWire struct {
	Actual                *string          `json:"Actual,omitempty"`
	Expected              *string          `json:"Expected,omitempty"`
	Reason                *string          `json:"Reason,omitempty"`
	Remediation           *string          `json:"Remediation,omitempty"`
	Scope                 findingScopeWire `json:"Scope"`
	CertificateIdentifier string           `json:"CertificateIdentifier"`
	FindingID             string           `json:"FindingId"`
	RuleID                string           `json:"RuleId"`
	Severity              string           `json:"Severity"`
	EvaluatedAt           float64          `json:"EvaluatedAt"`
}

type listFindingsOutput struct {
	NextToken              *string       `json:"NextToken,omitempty"`
	HighestFindingSeverity string        `json:"HighestFindingSeverity"`
	TotalCountRelation     string        `json:"TotalCountRelation"`
	Findings               []findingWire `json:"Findings"`
	TotalCount             int64         `json:"TotalCount"`
}

func (h *Handler) jsonListInventoryFindings(ctx context.Context, body []byte) (any, error) {
	var in listInventoryInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	limit, err := in.limit()
	if err != nil {
		return nil, err
	}

	pg, total, highest, err := h.Backend.ListInventoryFindings(
		ctx,
		in.CertificateIdentifier,
		in.Severity,
		in.NextToken,
		limit,
	)
	if err != nil {
		return nil, err
	}

	out := &listFindingsOutput{
		Findings: make([]findingWire, 0, len(pg.Data)), TotalCount: int64(total), TotalCountRelation: countExact,
		HighestFindingSeverity: highest, NextToken: strOrNil(pg.Next),
	}

	for i := range pg.Data {
		f := &pg.Data[i]
		out.Findings = append(out.Findings, findingWire{
			CertificateIdentifier: f.CertARN,
			EvaluatedAt:           awstime.Epoch(f.EvaluatedAt),
			FindingID:             f.ID,
			RuleID:                f.Rule,
			Severity:              f.Severity,
			Scope: findingScopeWire{
				Series: seriesWire{AccountID: f.Account, CertificateArn: f.CertARN, Region: f.Region},
			},
			Actual: strOrNil(
				f.Actual,
			),
			Expected:    strOrNil(f.Expected),
			Reason:      strOrNil(f.Reason),
			Remediation: strOrNil(f.Remediation),
		})
	}

	return out, nil
}

type acmMetadataOptionsWire struct {
	Export           string `json:"Export,omitempty"`
	ValidationMethod string `json:"ValidationMethod,omitempty"`
}

type acmMetadataWire struct {
	IssuedAt                 *float64                `json:"IssuedAt,omitempty"`
	RevokedAt                *float64                `json:"RevokedAt,omitempty"`
	CertificateAuthorityArn  *string                 `json:"CertificateAuthorityArn,omitempty"`
	Serial                   *string                 `json:"Serial,omitempty"`
	CreatedAt                *float64                `json:"CreatedAt,omitempty"`
	DomainName               *string                 `json:"DomainName,omitempty"`
	ImportedAt               *float64                `json:"ImportedAt,omitempty"`
	InUseByCount             *int64                  `json:"InUseByCount,omitempty"`
	NotAfter                 *float64                `json:"NotAfter,omitempty"`
	Options                  *acmMetadataOptionsWire `json:"Options,omitempty"`
	ManagedBy                string                  `json:"ManagedBy,omitempty"`
	RenewalEligibility       string                  `json:"RenewalEligibility,omitempty"`
	RevocationReason         string                  `json:"RevocationReason,omitempty"`
	CertificateKeyPairOrigin string                  `json:"CertificateKeyPairOrigin,omitempty"`
	Status                   string                  `json:"Status,omitempty"`
	Type                     string                  `json:"Type,omitempty"`
	UpdatedAt                float64                 `json:"UpdatedAt"`
}

type pcaMetadataWire struct {
	CreatedAt                  *float64 `json:"CreatedAt,omitempty"`
	LastStateChangeAt          *float64 `json:"LastStateChangeAt,omitempty"`
	NotAfter                   *float64 `json:"NotAfter,omitempty"`
	NotBefore                  *float64 `json:"NotBefore,omitempty"`
	RestorableUntil            *float64 `json:"RestorableUntil,omitempty"`
	Serial                     *string  `json:"Serial,omitempty"`
	KeyStorageSecurityStandard string   `json:"KeyStorageSecurityStandard,omitempty"`
	Status                     string   `json:"Status,omitempty"`
	Type                       string   `json:"Type,omitempty"`
	UsageMode                  string   `json:"UsageMode,omitempty"`
	UpdatedAt                  float64  `json:"UpdatedAt"`
}

type relatedMetadataWire struct {
	AcmCertificate          *acmMetadataWire `json:"AcmCertificate,omitempty"`
	PcaCertificateAuthority *pcaMetadataWire `json:"PcaCertificateAuthority,omitempty"`
}

type relatedWire struct {
	Metadata          *relatedMetadataWire `json:"Metadata,omitempty"`
	ResourceArn       string               `json:"ResourceArn"`
	ResourceType      string               `json:"ResourceType"`
	AssociationStatus string               `json:"AssociationStatus,omitempty"`
	IssuanceType      string               `json:"IssuanceType,omitempty"`
}

func acmMetadata(c *Certificate, now time.Time) *acmMetadataWire {
	origin := "AWS_MANAGED"
	if c.Type == certTypeImported {
		origin = "CUSTOMER_PROVIDED"
	}

	export := c.ExportPref
	if export == "" {
		export = inventoryStatusDisabled
	}

	m := &acmMetadataWire{
		UpdatedAt: awstime.Epoch(
			now,
		), CertificateKeyPairOrigin: origin, CreatedAt: epochOrNil(c.CreatedAt), DomainName: strOrNil(c.DomainName),
		InUseByCount: new(int64(len(c.InUseBy))), ManagedBy: c.ManagedBy, NotAfter: epochOrNil(c.NotAfter),
		RenewalEligibility: c.RenewalEligibility, RevocationReason: c.RevocationReason, Serial: strOrNil(c.Serial),
		Status: c.Status, Type: c.Type,
		CertificateAuthorityArn: strOrNil(c.CertificateAuthorityArn),
		Options:                 &acmMetadataOptionsWire{Export: export, ValidationMethod: c.ValidationMethod},
	}

	if c.IssuedAt != nil {
		m.IssuedAt = epochOrNil(*c.IssuedAt)
	}

	if c.ImportedAt != nil {
		m.ImportedAt = epochOrNil(*c.ImportedAt)
	}

	if c.RevokedAt != nil {
		m.RevokedAt = epochOrNil(*c.RevokedAt)
	}

	return m
}

type listRelatedOutput struct {
	NextToken          *string       `json:"NextToken,omitempty"`
	TotalCountRelation string        `json:"TotalCountRelation"`
	RelatedResources   []relatedWire `json:"RelatedResources"`
	TotalCount         int64         `json:"TotalCount"`
}

func (h *Handler) jsonListInventoryRelatedResources(ctx context.Context, body []byte) (any, error) {
	var in listInventoryInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	limit, err := in.limit()
	if err != nil {
		return nil, err
	}

	pg, total, err := h.Backend.ListInventoryRelatedResources(ctx, in.CertificateIdentifier, in.NextToken, limit)
	if err != nil {
		return nil, err
	}

	out := &listRelatedOutput{
		RelatedResources:   make([]relatedWire, 0, len(pg.Data)),
		TotalCount:         int64(total),
		TotalCountRelation: countExact,
		NextToken:          strOrNil(pg.Next),
	}

	for i := range pg.Data {
		r := &pg.Data[i]
		w := relatedWire{
			ResourceArn:       r.ARN,
			ResourceType:      r.Type,
			AssociationStatus: r.Association,
			IssuanceType:      r.Issuance,
		}

		switch {
		case r.Cert != nil:
			w.Metadata = &relatedMetadataWire{AcmCertificate: acmMetadata(r.Cert, r.UpdatedAt)}
		case r.CA != nil:
			w.Metadata = &relatedMetadataWire{PcaCertificateAuthority: &pcaMetadataWire{
				UpdatedAt: awstime.Epoch(
					r.UpdatedAt,
				), CreatedAt: epochOrNil(r.CA.CreatedAt), KeyStorageSecurityStandard: r.CA.KeyStorageStandard,
				LastStateChangeAt: epochOrNil(
					r.CA.LastStateChange,
				), NotAfter: epochOrNil(r.CA.NotAfter), NotBefore: epochOrNil(r.CA.NotBefore),
				RestorableUntil: epochOrNil(
					r.CA.RestorableUntil,
				), Serial: strOrNil(r.CA.Serial), Status: r.CA.Status, Type: r.CA.Type, UsageMode: r.CA.UsageMode,
			}}
		}

		out.RelatedResources = append(out.RelatedResources, w)
	}

	return out, nil
}

type usageTargetWire struct {
	Arn string `json:"Arn"`
}

type usageWire struct {
	AccountID             *string         `json:"AccountId,omitempty"`
	Region                *string         `json:"Region,omitempty"`
	Target                usageTargetWire `json:"Target"`
	CertificateIdentifier string          `json:"CertificateIdentifier"`
	LastObservedAt        float64         `json:"LastObservedAt"`
}

type listUsagesOutput struct {
	NextToken          *string     `json:"NextToken,omitempty"`
	TotalCountRelation string      `json:"TotalCountRelation"`
	Usages             []usageWire `json:"Usages"`
	TotalCount         int64       `json:"TotalCount"`
}

func (h *Handler) jsonListInventoryUsages(ctx context.Context, body []byte) (any, error) {
	var in listInventoryInput
	if err := decodeInventoryInput(body, &in); err != nil {
		return nil, err
	}

	limit, err := in.limit()
	if err != nil {
		return nil, err
	}

	pg, total, err := h.Backend.ListInventoryUsages(ctx, in.CertificateIdentifier, in.NextToken, limit)
	if err != nil {
		return nil, err
	}

	out := &listUsagesOutput{
		Usages:             make([]usageWire, 0, len(pg.Data)),
		TotalCount:         int64(total),
		TotalCountRelation: countExact,
		NextToken:          strOrNil(pg.Next),
	}
	for _, u := range pg.Data {
		out.Usages = append(out.Usages, usageWire{
			CertificateIdentifier: u.CertARN,
			LastObservedAt:        awstime.Epoch(u.ObservedAt),
			Target:                usageTargetWire{Arn: u.TargetARN},
			AccountID:             strOrNil(u.Account),
			Region:                strOrNil(u.Region),
		})
	}

	return out, nil
}
