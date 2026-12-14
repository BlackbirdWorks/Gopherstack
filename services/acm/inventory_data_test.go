package acm_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	acmsdk "github.com/aws/aws-sdk-go-v2/service/acm"
	"github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/acm"
)

const lbARN = "arn:aws:elasticloadbalancing:us-east-1:" + acctMgmt + ":loadbalancer/app/web/1"

type fakeCA struct {
	err   error
	calls []string
}

func (f *fakeCA) record(op string) error {
	f.calls = append(f.calls, op)

	return f.err
}

func (f *fakeCA) DeleteCertificateAuthority(_ context.Context, arn string, _ int32) error {
	return f.record("delete " + arn)
}

func (f *fakeCA) RestoreCertificateAuthority(_ context.Context, arn string) error {
	return f.record("restore " + arn)
}

func (f *fakeCA) UpdateCertificateAuthority(_ context.Context, arn, status string, _ *acm.CARevocation) error {
	return f.record("update " + arn + " " + status)
}

func (f *fakeCA) RevokeIssuedCertificate(_ context.Context, arn, serial, _ string) error {
	return f.record("revoke " + arn + " " + serial)
}

func (f *fakeCA) DescribeCertificateAuthority(_ context.Context, _ string) (acm.CAInfo, error) {
	return acm.CAInfo{Status: "ACTIVE", Type: "ROOT", UsageMode: "GENERAL_PURPOSE", Serial: "01"}, nil
}

type inventoryFixture struct {
	env            *orgEnv
	c1, c2, c3, c4 *acm.Certificate
}

func newInventoryFixture(t *testing.T) *inventoryFixture {
	t.Helper()

	env := newOrgEnv(t, newFakeOrg(true), &fakeCA{})
	f := &inventoryFixture{env: env}
	f.c1 = env.cert(t, acctMgmt, homeRegion, "a.example.com", "b.example.com")
	f.c2 = env.cert(t, acctMember, homeRegion, "m.example.org")
	f.c3 = env.cert(t, acctMember, "us-west-2", "w.example.org")
	f.c4 = env.cert(t, acctOther, homeRegion, "o.example.net")
	env.cert(t, acctInactive, homeRegion, "x.example.net")
	env.cert(t, acctStranger, homeRegion, "s.example.net")

	env.backend.AddInUseBy(callCtx(acctMgmt, homeRegion), f.c1.ARN, lbARN)
	env.putConfig(t)

	return f
}

func domainPred(match types.DomainMatch, v string) types.InventoryFilterStatement {
	return &types.InventoryFilterStatementMemberFilter{Value: &types.InventoryFilterPredicateMemberDomain{
		Value: types.DomainPredicate{Match: match, Value: aws.String(v)},
	}}
}

func pred(p types.InventoryFilterPredicate) types.InventoryFilterStatement {
	return &types.InventoryFilterStatementMemberFilter{Value: p}
}

func identifiers(out *acmsdk.SearchInventoryOutput) []string {
	ids := make([]string, 0, len(out.Certificates))
	for _, c := range out.Certificates {
		ids = append(ids, aws.ToString(c.Identifier))
	}

	return ids
}

func TestInventory_SearchFilters(t *testing.T) {
	t.Parallel()

	f := newInventoryFixture(t)
	client := f.env.client(t, acctMgmt, homeRegion)
	now := time.Now()

	tests := []struct {
		filter types.InventoryFilterStatement
		name   string
		want   []string
	}{
		{name: "no_filter", filter: nil, want: []string{f.c1.ARN, f.c2.ARN, f.c3.ARN, f.c4.ARN}},
		{
			name:   "domain_equals_san",
			filter: domainPred(types.DomainMatchEquals, "B.example.com"),
			want:   []string{f.c1.ARN},
		},
		{
			name:   "domain_in_domain",
			filter: domainPred(types.DomainMatchInDomain, "example.org"),
			want:   []string{f.c2.ARN, f.c3.ARN},
		},
		{
			name:   "domain_contains",
			filter: domainPred(types.DomainMatchContains, "example"),
			want:   []string{f.c1.ARN, f.c2.ARN, f.c3.ARN, f.c4.ARN},
		},
		{
			name:   "region",
			filter: pred(&types.InventoryFilterPredicateMemberRegion{Value: "us-west-2"}),
			want:   []string{f.c3.ARN},
		},
		{
			name:   "account",
			filter: pred(&types.InventoryFilterPredicateMemberAccountId{Value: acctOther}),
			want:   []string{f.c4.ARN},
		},
		{
			name:   "unknown_account",
			filter: pred(&types.InventoryFilterPredicateMemberAccountId{Value: acctStranger}),
			want:   nil,
		},
		{
			name:   "in_use",
			filter: pred(&types.InventoryFilterPredicateMemberUsageStatus{Value: types.InventoryUsageStatusInUse}),
			want:   []string{f.c1.ARN},
		},
		{
			name:   "identifier",
			filter: pred(&types.InventoryFilterPredicateMemberIdentifier{Value: f.c4.ARN}),
			want:   []string{f.c4.ARN},
		},
		{
			name:   "issuance_amazon",
			filter: pred(&types.InventoryFilterPredicateMemberIssuanceType{Value: types.IssuanceTypeAmazonIssued}),
			want:   []string{f.c1.ARN, f.c2.ARN, f.c3.ARN, f.c4.ARN},
		},
		{
			name:   "issuance_imported",
			filter: pred(&types.InventoryFilterPredicateMemberIssuanceType{Value: types.IssuanceTypeImported}),
			want:   nil,
		},
		{
			name:   "key_algorithm",
			filter: pred(&types.InventoryFilterPredicateMemberKeyAlgorithm{Value: types.InventoryKeyAlgorithmRsa2048}),
			want:   []string{f.c1.ARN, f.c2.ARN, f.c3.ARN, f.c4.ARN},
		},
		{
			name: "not_after_none",
			filter: pred(
				&types.InventoryFilterPredicateMemberNotAfter{
					Value: types.InventoryTimeRange{Before: aws.Time(now.Add(24 * time.Hour))},
				},
			),
			want: nil,
		},
		{
			name: "not_after_all",
			filter: pred(
				&types.InventoryFilterPredicateMemberNotAfter{
					Value: types.InventoryTimeRange{After: aws.Time(now.Add(24 * time.Hour))},
				},
			),
			want: []string{f.c1.ARN, f.c2.ARN, f.c3.ARN, f.c4.ARN},
		},
		{
			name: "related_pca",
			filter: pred(
				&types.InventoryFilterPredicateMemberRelatedResourceType{
					Value: types.RelatedResourceTypePcaCertificateAuthority,
				},
			),
			want: nil,
		},
		{
			name: "not",
			filter: &types.InventoryFilterStatementMemberNot{
				Value: pred(&types.InventoryFilterPredicateMemberAccountId{Value: acctMember}),
			},
			want: []string{f.c1.ARN, f.c4.ARN},
		},
		{name: "and", filter: &types.InventoryFilterStatementMemberAnd{Value: []types.InventoryFilterStatement{
			domainPred(types.DomainMatchContains, "example"),
			pred(&types.InventoryFilterPredicateMemberRegion{Value: homeRegion}),
			&types.InventoryFilterStatementMemberNot{
				Value: pred(&types.InventoryFilterPredicateMemberAccountId{Value: acctMember}),
			},
		}}, want: []string{f.c1.ARN, f.c4.ARN}},
		{name: "or", filter: &types.InventoryFilterStatementMemberOr{Value: []types.InventoryFilterStatement{
			pred(&types.InventoryFilterPredicateMemberIdentifier{Value: f.c2.ARN}),
			pred(&types.InventoryFilterPredicateMemberIdentifier{Value: f.c3.ARN}),
		}}, want: []string{f.c2.ARN, f.c3.ARN}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := client.SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{
				Filter: tc.filter, SortBy: types.SortFieldSubject, SortOrder: types.InventorySortOrderAscending,
			})
			require.NoError(t, err)
			assert.ElementsMatch(t, tc.want, identifiers(out))
			assert.EqualValues(t, len(tc.want), aws.ToInt64(out.TotalCount))
			assert.Equal(t, types.TotalCountRelationExact, out.TotalCountRelation)
		})
	}
}

func TestInventory_SearchFilterLimits(t *testing.T) {
	t.Parallel()

	client := newInventoryFixture(t).env.client(t, acctMgmt, homeRegion)
	leaf := pred(&types.InventoryFilterPredicateMemberRegion{Value: homeRegion})

	many := make([]types.InventoryFilterStatement, 0, 21)
	for range 21 {
		many = append(many, leaf)
	}

	wide := make([]types.InventoryFilterStatement, 0, 16)
	for range 16 {
		wide = append(wide, leaf)
	}

	tests := []struct {
		filter types.InventoryFilterStatement
		name   string
	}{
		{
			name:   "empty_and",
			filter: &types.InventoryFilterStatementMemberAnd{Value: []types.InventoryFilterStatement{}},
		},
		{name: "too_wide", filter: &types.InventoryFilterStatementMemberOr{Value: wide}},
		{
			name: "too_deep",
			filter: &types.InventoryFilterStatementMemberNot{Value: &types.InventoryFilterStatementMemberNot{
				Value: &types.InventoryFilterStatementMemberNot{Value: leaf},
			}},
		},
		{
			name: "too_many_predicates",
			filter: &types.InventoryFilterStatementMemberAnd{Value: []types.InventoryFilterStatement{
				&types.InventoryFilterStatementMemberOr{Value: wide[:15]},
				&types.InventoryFilterStatementMemberOr{Value: many[:6]},
			}},
		},
		{name: "bad_enum", filter: pred(&types.InventoryFilterPredicateMemberKeyAlgorithm{Value: "RSA_9"})},
		{name: "short_contains", filter: domainPred(types.DomainMatchContains, "ab")},
		{name: "bad_range", filter: pred(&types.InventoryFilterPredicateMemberNotAfter{Value: types.InventoryTimeRange{
			After: aws.Time(time.Unix(2000, 0)), Before: aws.Time(time.Unix(1000, 0)),
		}})},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := client.SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{Filter: tc.filter})
			requireAPICode(t, err, "ValidationException")
		})
	}
}

func TestInventory_SearchPaging(t *testing.T) {
	t.Parallel()

	f := newInventoryFixture(t)
	client := f.env.client(t, acctMgmt, homeRegion)

	in := &acmsdk.SearchInventoryInput{
		MaxResults: aws.Int32(3),
		SortBy:     types.SortFieldSubject,
		SortOrder:  types.InventorySortOrderAscending,
	}
	first, err := client.SearchInventory(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, first.Certificates, 3)
	require.NotNil(t, first.NextToken)

	in.NextToken = first.NextToken
	second, err := client.SearchInventory(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, second.Certificates, 1)
	assert.Nil(t, second.NextToken)
	assert.EqualValues(t, 4, aws.ToInt64(second.TotalCount))

	seen := append(identifiers(first), identifiers(second)...)
	assert.ElementsMatch(t, []string{f.c1.ARN, f.c2.ARN, f.c3.ARN, f.c4.ARN}, seen)

	_, err = client.SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{
		MaxResults: aws.Int32(3), NextToken: first.NextToken, SortBy: types.SortFieldNotBefore,
	})
	requireAPICode(t, err, "ValidationException")

	_, err = client.SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{MaxResults: aws.Int32(101)})
	requireAPICode(t, err, "ValidationException")
}

func TestInventory_SearchResultShape(t *testing.T) {
	t.Parallel()

	f := newInventoryFixture(t)
	out, err := f.env.client(t, acctMgmt, homeRegion).SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{
		Filter: pred(&types.InventoryFilterPredicateMemberIdentifier{Value: f.c1.ARN}),
	})
	require.NoError(t, err)
	require.Len(t, out.Certificates, 1)

	c := out.Certificates[0]
	assert.Equal(t, []string{"a.example.com", "b.example.com"}, c.Identity.Identifiers)
	assert.Equal(t, types.MaterialTypeX509Certificate, c.MaterialType)
	assert.EqualValues(t, 1, aws.ToInt64(c.UsageCount))
	assert.EqualValues(t, 1, aws.ToInt64(c.RelatedResourceCount))
	assert.Equal(t, types.CertificateHealthSeverityHealthy, c.HighestFindingSeverity)
	require.NotNil(t, c.X509Details)
	assert.Equal(t, types.IssuanceTypeAmazonIssued, c.X509Details.IssuanceType)
	assert.Equal(t, types.InventoryKeyAlgorithmRsa2048, c.X509Details.KeyAlgorithm)
	assert.EqualValues(t, 2048, aws.ToInt32(c.X509Details.KeySizeBits))
	assert.WithinDuration(t, aws.ToTime(c.Validity.NotAfter), aws.ToTime(c.X509Details.NotAfter), time.Second)
}

func TestInventory_Scope(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		account types.AccountScope
		region  types.RegionalScope
		want    int64
	}{
		{
			name:    "all",
			account: types.AccountScope{Mode: types.AccountScopeModeAllAccounts},
			region:  types.RegionalScope{Mode: types.RegionalScopeModeAllRegions},
			want:    4,
		},
		{
			name:    "include_account",
			account: types.AccountScope{Mode: types.AccountScopeModeInclude, AccountIds: []string{acctOther}},
			region:  types.RegionalScope{Mode: types.RegionalScopeModeAllRegions},
			want:    1,
		},
		{
			name:    "include_ou",
			account: types.AccountScope{Mode: types.AccountScopeModeInclude, OrganizationalUnitIds: []string{ouMember}},
			region:  types.RegionalScope{Mode: types.RegionalScopeModeAllRegions},
			want:    2,
		},
		{
			name:    "exclude_account",
			account: types.AccountScope{Mode: types.AccountScopeModeExclude, AccountIds: []string{acctMember}},
			region:  types.RegionalScope{Mode: types.RegionalScopeModeAllRegions},
			want:    2,
		},
		{
			name:    "include_region",
			account: types.AccountScope{Mode: types.AccountScopeModeAllAccounts},
			region:  types.RegionalScope{Mode: types.RegionalScopeModeInclude, Regions: []string{"us-west-2"}},
			want:    1,
		},
		{
			name:    "exclude_region",
			account: types.AccountScope{Mode: types.AccountScopeModeAllAccounts},
			region:  types.RegionalScope{Mode: types.RegionalScopeModeExclude, Regions: []string{"us-west-2"}},
			want:    3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fresh := newOrgEnv(t, newFakeOrg(true), nil)
			for _, a := range []string{acctMgmt, acctMember, acctOther} {
				fresh.cert(t, a, homeRegion, a+".example.com")
			}

			fresh.cert(t, acctMember, "us-west-2", "west.example.com")

			fc := fresh.client(t, acctMgmt, homeRegion)
			in := basePut()
			in.AccountScope, in.RegionalScope = &tc.account, &tc.region
			_, err := fc.PutInventoryConfiguration(t.Context(), in)
			require.NoError(t, err)

			out, err := fc.SearchInventory(t.Context(), &acmsdk.SearchInventoryInput{})
			require.NoError(t, err)
			assert.Equal(t, tc.want, aws.ToInt64(out.TotalCount))
		})
	}
}

func TestInventory_FindingsUsagesRelated(t *testing.T) {
	t.Parallel()

	f := newInventoryFixture(t)
	b := f.env.backend
	west := callCtx(acctMember, "us-west-2")

	b.AddInUseBy(west, f.c3.ARN, "arn:aws:elasticloadbalancing:us-west-2:"+acctMember+":loadbalancer/app/api/2")
	require.NoError(t, b.ExpireCertificate(west, f.c3.ARN))

	priv, reqErr := b.RequestCertificate(
		callCtx(acctMgmt, homeRegion),
		"p.example.com",
		"PRIVATE",
		"",
		"",
		"",
		"arn:aws:acm-pca:us-east-1:"+acctMgmt+":certificate-authority/abc",
		"",
		nil,
	)
	require.NoError(t, reqErr)

	client := f.env.client(t, acctMgmt, homeRegion)

	t.Run("expired_in_use", func(t *testing.T) {
		t.Parallel()

		out, err := client.ListInventoryFindings(
			t.Context(),
			&acmsdk.ListInventoryFindingsInput{CertificateIdentifier: aws.String(f.c3.ARN)},
		)
		require.NoError(t, err)
		require.Len(t, out.Findings, 2)
		assert.Equal(t, types.FindingRuleIdExpiredCertificateInUse, out.Findings[0].RuleId)
		assert.Equal(t, types.FindingSeverityCritical, out.Findings[0].Severity)
		assert.Equal(t, types.FindingRuleIdNoValidCertificate, out.Findings[1].RuleId)
		assert.Equal(t, types.CertificateHealthSeverityCritical, out.HighestFindingSeverity)
		assert.EqualValues(t, 2, aws.ToInt64(out.TotalCount))

		series := out.Findings[0].Scope.(*types.FindingScopeMemberSeries).Value
		assert.Equal(t, acctMember, aws.ToString(series.AccountId))
		assert.Equal(t, "us-west-2", aws.ToString(series.Region))

		again, err := client.ListInventoryFindings(
			t.Context(),
			&acmsdk.ListInventoryFindingsInput{CertificateIdentifier: aws.String(f.c3.ARN)},
		)
		require.NoError(t, err)
		assert.Equal(t, out.Findings[0].EvaluatedAt, again.Findings[0].EvaluatedAt)
		assert.Equal(t, out.Findings[0].FindingId, again.Findings[0].FindingId)
	})

	t.Run("severity_and_paging", func(t *testing.T) {
		t.Parallel()

		high, err := client.ListInventoryFindings(t.Context(), &acmsdk.ListInventoryFindingsInput{
			CertificateIdentifier: aws.String(f.c3.ARN), Severity: types.FindingSeverityHigh,
		})
		require.NoError(t, err)
		require.Len(t, high.Findings, 1)
		assert.EqualValues(t, 1, aws.ToInt64(high.TotalCount))

		page1, err := client.ListInventoryFindings(t.Context(), &acmsdk.ListInventoryFindingsInput{
			CertificateIdentifier: aws.String(f.c3.ARN), MaxResults: aws.Int32(1),
		})
		require.NoError(t, err)
		require.Len(t, page1.Findings, 1)
		require.NotNil(t, page1.NextToken)

		_, err = client.ListInventoryFindings(t.Context(), &acmsdk.ListInventoryFindingsInput{
			CertificateIdentifier: aws.String(f.c2.ARN), NextToken: page1.NextToken,
		})
		requireAPICode(t, err, "ValidationException")
	})

	t.Run("healthy_and_unused", func(t *testing.T) {
		t.Parallel()

		healthy, err := client.ListInventoryFindings(
			t.Context(),
			&acmsdk.ListInventoryFindingsInput{CertificateIdentifier: aws.String(f.c1.ARN)},
		)
		require.NoError(t, err)
		assert.Empty(t, healthy.Findings)
		assert.Equal(t, types.CertificateHealthSeverityHealthy, healthy.HighestFindingSeverity)

		unused, err := client.ListInventoryFindings(
			t.Context(),
			&acmsdk.ListInventoryFindingsInput{CertificateIdentifier: aws.String(f.c2.ARN)},
		)
		require.NoError(t, err)
		require.Len(t, unused.Findings, 1)
		assert.Equal(t, types.FindingRuleIdNoUsageEvidence, unused.Findings[0].RuleId)
		assert.Equal(t, types.FindingReasonNotInUse, unused.Findings[0].Reason)
		assert.Equal(t, types.CertificateHealthSeverityInformational, unused.HighestFindingSeverity)
	})

	t.Run("unknown_certificate", func(t *testing.T) {
		t.Parallel()

		for _, id := range []string{"arn:aws:acm:us-east-1:" + acctMgmt + ":certificate/missing", f.c3.ARN + "x"} {
			_, err := client.ListInventoryFindings(
				t.Context(),
				&acmsdk.ListInventoryFindingsInput{CertificateIdentifier: aws.String(id)},
			)
			requireAPICode(t, err, "ResourceNotFoundException")
		}
	})

	t.Run("usages", func(t *testing.T) {
		t.Parallel()

		out, err := client.ListInventoryUsages(
			t.Context(),
			&acmsdk.ListInventoryUsagesInput{CertificateIdentifier: aws.String(f.c1.ARN)},
		)
		require.NoError(t, err)
		require.Len(t, out.Usages, 1)
		assert.EqualValues(t, 1, aws.ToInt64(out.TotalCount))
		assert.Equal(t, lbARN, out.Usages[0].Target.(*types.UsageTargetMemberArn).Value)
		assert.Equal(t, acctMgmt, aws.ToString(out.Usages[0].AccountId))
		assert.Equal(t, homeRegion, aws.ToString(out.Usages[0].Region))
		assert.WithinDuration(t, time.Now(), aws.ToTime(out.Usages[0].LastObservedAt), time.Minute)

		none, err := client.ListInventoryUsages(
			t.Context(),
			&acmsdk.ListInventoryUsagesInput{CertificateIdentifier: aws.String(f.c2.ARN)},
		)
		require.NoError(t, err)
		assert.Empty(t, none.Usages)
	})

	t.Run("related", func(t *testing.T) {
		t.Parallel()

		out, err := client.ListInventoryRelatedResources(
			t.Context(),
			&acmsdk.ListInventoryRelatedResourcesInput{CertificateIdentifier: aws.String(priv.ARN)},
		)
		require.NoError(t, err)
		require.Len(t, out.RelatedResources, 2)
		assert.EqualValues(t, 2, aws.ToInt64(out.TotalCount))
		assert.Equal(t, types.RelatedResourceTypePcaCertificateAuthority, out.RelatedResources[0].ResourceType)
		ca := out.RelatedResources[0].Metadata.(*types.InventoryRelatedResourceMetadataMemberPcaCertificateAuthority).Value
		assert.Equal(t, types.PrivateCaMetadataCertificateAuthorityStatusActive, ca.Status)
		assert.Equal(t, types.RelatedResourceTypeAcmCertificate, out.RelatedResources[1].ResourceType)
		assert.Equal(t, types.InventoryAssociationStatusCurrent, out.RelatedResources[1].AssociationStatus)
		assert.Equal(t, types.IssuanceTypePrivateCaIssued, out.RelatedResources[1].IssuanceType)
		acmMeta := out.RelatedResources[1].Metadata.(*types.InventoryRelatedResourceMetadataMemberAcmCertificate).Value
		assert.Equal(t, "p.example.com", aws.ToString(acmMeta.DomainName))

		_, err = client.ListInventoryRelatedResources(t.Context(), &acmsdk.ListInventoryRelatedResourcesInput{
			CertificateIdentifier: aws.String(f.c4.ARN + "x"),
		})
		requireAPICode(t, err, "ResourceNotFoundException")
	})
}

func TestInventory_Insights(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newInventoryFixture(t)
		client := f.env.client(t, acctMgmt, homeRegion)
		time.Sleep(3 * time.Second)

		out, err := client.GetInventoryInsights(t.Context(), &acmsdk.GetInventoryInsightsInput{
			RequestedAggregates: []types.InventoryAggregateRequest{
				&types.InventoryAggregateRequestMemberExpiryWindow{},
				&types.InventoryAggregateRequestMemberRegion{},
				&types.InventoryAggregateRequestMemberInUse{},
				&types.InventoryAggregateRequestMemberIssuanceType{},
				&types.InventoryAggregateRequestMemberKeyAlgorithm{},
				&types.InventoryAggregateRequestMemberHighestFindingSeverity{
					Value: types.InventoryHighestFindingSeverityOptions{
						GroupBy: types.InventoryHighestFindingSeverityGroupByCertificateType,
					},
				},
			},
		})
		require.NoError(t, err)
		assert.EqualValues(t, 4, aws.ToInt64(out.CertificateCount))
		require.NotNil(t, out.UpdatedAt)
		require.Len(t, out.Aggregates, 6)

		expiry := out.Aggregates[0]
		require.Len(t, expiry.Groups, 6)
		assert.EqualValues(t, 4, aws.ToInt64(expiry.Groups[5].Count))
		assert.Nil(t, expiry.Groups[5].MaxDays)
		assert.EqualValues(t, -1, aws.ToInt32(expiry.Groups[0].MaxDays))

		region := out.Aggregates[1]
		require.Len(t, region.Groups, 2)
		assert.Equal(t, homeRegion, aws.ToString(region.Groups[0].Value))
		assert.EqualValues(t, 3, aws.ToInt64(region.Groups[0].Count))

		inUse := out.Aggregates[2]
		require.Len(t, inUse.Groups, 2)
		assert.Equal(t, "false", aws.ToString(inUse.Groups[0].Value))
		assert.EqualValues(t, 3, aws.ToInt64(inUse.Groups[0].Count))

		assert.Equal(t, "AMAZON_ISSUED", aws.ToString(out.Aggregates[3].Groups[0].Value))
		assert.Equal(t, "RSA_2048", aws.ToString(out.Aggregates[4].Groups[0].Value))

		severity := out.Aggregates[5]
		require.Len(t, severity.CertificateTypeGroups, 1)
		assert.Equal(t, types.InventoryCertificateTypePublicTls, severity.CertificateTypeGroups[0].CertificateType)
		assert.EqualValues(t, 4, aws.ToInt64(severity.CertificateTypeGroups[0].CertificateCount))

		_, err = client.GetInventoryInsights(t.Context(), &acmsdk.GetInventoryInsightsInput{
			RequestedAggregates: []types.InventoryAggregateRequest{
				&types.InventoryAggregateRequestMemberRegion{}, &types.InventoryAggregateRequestMemberRegion{},
			},
		})
		requireAPICode(t, err, "ValidationException")
	})
}

func TestInventory_Persistence(t *testing.T) {
	t.Parallel()

	f := newInventoryFixture(t)
	b := f.env.backend
	ctx := callCtx(acctMgmt, homeRegion)

	first, _, _, err := b.ListInventoryFindings(ctx, f.c2.ARN, "", "", 0)
	require.NoError(t, err)
	require.Len(t, first.Data, 1)

	cfg, err := b.GetInventoryConfiguration(ctx)
	require.NoError(t, err)

	snap := b.Snapshot(ctx)
	require.NotEmpty(t, snap)

	restored := acm.NewInMemoryBackend(acctMgmt, homeRegion)
	restored.SetOrgReader(newFakeOrg(true))
	require.NoError(t, restored.Restore(ctx, snap))

	got, err := restored.GetInventoryConfiguration(ctx)
	require.NoError(t, err)
	assert.Equal(t, cfg.HomeRegion, got.HomeRegion)
	assert.Equal(t, cfg.Tier, got.Tier)
	assert.Equal(t, cfg.AccountScope, got.AccountScope)

	again, _, _, err := restored.ListInventoryFindings(ctx, f.c2.ARN, "", "", 0)
	require.NoError(t, err)
	require.Len(t, again.Data, 1)
	assert.Equal(t, first.Data[0].ID, again.Data[0].ID)
	assert.Equal(t, first.Data[0].EvaluatedAt, again.Data[0].EvaluatedAt)

	usages, _, err := restored.ListInventoryUsages(ctx, f.c1.ARN, "", 0)
	require.NoError(t, err)
	require.Len(t, usages.Data, 1)
	assert.Equal(t, lbARN, usages.Data[0].TargetARN)
}

func TestACM_ListCertificatesIsAccountScoped(t *testing.T) {
	t.Parallel()

	f := newInventoryFixture(t)
	b := f.env.backend

	for _, tc := range []struct {
		account string
		want    int
	}{{acctMgmt, 1}, {acctMember, 1}, {acctOther, 1}, {acctStranger, 1}} {
		pg, err := b.ListCertificates(callCtx(tc.account, homeRegion), acm.ListCertificatesParams{})
		require.NoError(t, err)
		assert.Len(t, pg.Data, tc.want, tc.account)
	}
}
