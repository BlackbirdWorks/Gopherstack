package route53resolver_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	route53resolversdk "github.com/aws/aws-sdk-go-v2/service/route53resolver"
	"github.com/aws/aws-sdk-go-v2/service/route53resolver/types"
	"github.com/aws/smithy-go"
	"github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/route53resolver"
)

func autoBaseTime() time.Time { return time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC) }

type autoEnv struct {
	*dnsEnv

	client  *route53resolversdk.Client
	handler *route53resolver.Handler
	clock   *atomic.Int64
	groupID string
}

func newAutoEnv(t *testing.T) *autoEnv {
	t.Helper()

	e := newDNSEnv(t)
	clock := &atomic.Int64{}
	clock.Store(autoBaseTime().UnixNano())
	e.b.SetClock(func() time.Time { return time.Unix(0, clock.Load()).UTC() })

	h := route53resolver.NewHandler(e.b)
	ae := &autoEnv{dnsEnv: e, client: newTestRoute53ResolverClient(t, h), handler: h, clock: clock}

	grp, err := e.b.CreateFirewallRuleGroup(context.Background(), "grp", "")
	require.NoError(t, err)

	ae.groupID = grp.ID

	return ae
}

func (ae *autoEnv) at(t time.Time) { ae.clock.Store(t.UnixNano()) }

func (ae *autoEnv) associate(t *testing.T) {
	t.Helper()

	_, err := ae.b.AssociateFirewallRuleGroup(context.Background(), ae.groupID, vpc1, "a", "", "", 100)
	require.NoError(t, err)
}

func (ae *autoEnv) blockRule(t *testing.T, domains ...string) {
	t.Helper()

	ctx := context.Background()
	dl, err := ae.b.CreateFirewallDomainList(ctx, "block", "")
	require.NoError(t, err)

	_, err = ae.b.UpdateFirewallDomains(ctx, dl.ID, "ADD", domains)
	require.NoError(t, err)

	_, err = ae.b.CreateFirewallRule(ctx, route53resolver.CreateFirewallRuleParams{
		FirewallRuleGroupID: ae.groupID, Name: "block", Action: "BLOCK", BlockResponse: "NXDOMAIN",
		FirewallDomainListID: dl.ID, Priority: 20,
	})
	require.NoError(t, err)
}

func autoInput(groupID string, cfg *types.AutoAllowlistConfig) *route53resolversdk.CreateFirewallRuleInput {
	return &route53resolversdk.CreateFirewallRuleInput{
		FirewallRuleGroupId: aws.String(groupID),
		Name:                aws.String("auto"),
		Action:              types.ActionAllow,
		Priority:            aws.Int32(10),
		FirewallRuleType:    &types.FirewallRuleType{AutoAllowlist: cfg},
	}
}

func (ae *autoEnv) autoRule(t *testing.T, hours int32) *types.FirewallRule {
	t.Helper()

	out, err := ae.client.CreateFirewallRule(t.Context(), autoInput(ae.groupID, &types.AutoAllowlistConfig{
		InitialDataTimeframeHours: aws.Int32(hours),
	}))
	require.NoError(t, err)

	return out.FirewallRule
}

func (ae *autoEnv) observed(
	t *testing.T, tpid string, opts *types.ListFirewallRuleDomainsQueryOptions,
) []types.FirewallRuleDomain {
	t.Helper()

	out, err := ae.client.ListFirewallRuleDomains(t.Context(), &route53resolversdk.ListFirewallRuleDomainsInput{
		FirewallRuleGroupId:        aws.String(ae.groupID),
		FirewallThreatProtectionId: aws.String(tpid),
		QueryOptions:               opts,
	})
	require.NoError(t, err)

	return out.Domains
}

func domainNames(ds []types.FirewallRuleDomain) []string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, aws.ToString(d.DomainName))
	}

	return out
}

func errCode(err error) string {
	var ae smithy.APIError
	if !errors.As(err, &ae) {
		return ""
	}

	return ae.ErrorCode()
}

func observedPair(t *testing.T) (*autoEnv, string) {
	t.Helper()

	ae := newAutoEnv(t)
	ae.blockRule(t, "bad.example", "other.example")
	ae.associate(t)

	rule := ae.autoRule(t, 24)
	tpid := aws.ToString(rule.FirewallThreatProtectionId)

	for range 3 {
		ae.at(autoBaseTime())
		resp := ae.ask(vpc1Client, "bad.example", dns.TypeA)
		assert.Equal(t, dns.RcodeNameError, resp.Rcode)
	}

	ae.at(autoBaseTime().Add(10 * time.Minute))
	ae.ask(vpc1Client, "other.example", dns.TypeA)
	ae.ask(vpc1Client, "fine.example", dns.TypeA)

	return ae, tpid
}

func TestListFirewallRuleDomains_QueryOptions(t *testing.T) {
	t.Parallel()

	ae, tpid := observedPair(t)

	tests := []struct {
		opts *types.ListFirewallRuleDomainsQueryOptions
		name string
		want []string
	}{
		{name: "default newest first", want: []string{"other.example", "bad.example"}},
		{
			name: "time added asc",
			opts: &types.ListFirewallRuleDomainsQueryOptions{SortOrder: types.FirewallRuleDomainSortOrderAsc},
			want: []string{"bad.example", "other.example"},
		},
		{
			name: "total requests asc",
			opts: &types.ListFirewallRuleDomainsQueryOptions{
				SortBy: types.FirewallRuleDomainSortByTotalRequests, SortOrder: types.FirewallRuleDomainSortOrderAsc,
			},
			want: []string{"other.example", "bad.example"},
		},
		{
			name: "daily total desc",
			opts: &types.ListFirewallRuleDomainsQueryOptions{SortBy: types.FirewallRuleDomainSortByDailyTotal},
			want: []string{"bad.example", "other.example"},
		},
		{
			name: "name filter",
			opts: &types.ListFirewallRuleDomainsQueryOptions{DomainNameFilter: aws.String("bad")},
			want: []string{"bad.example"},
		},
		{
			name: "allowed filter empty",
			opts: &types.ListFirewallRuleDomainsQueryOptions{DomainStatus: types.FirewallDomainStatusFilterAllowed},
			want: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, domainNames(ae.observed(t, tpid, tc.opts)))
		})
	}
}

func TestAutoAllowlist_ObserveApproveDeny(t *testing.T) {
	t.Parallel()

	ae, tpid := observedPair(t)

	lst, err := ae.client.ListFirewallRules(t.Context(), &route53resolversdk.ListFirewallRulesInput{
		FirewallRuleGroupId: aws.String(ae.groupID),
	})
	require.NoError(t, err)

	var listID string

	for _, r := range lst.FirewallRules {
		if r.FirewallRuleType != nil && r.FirewallRuleType.AutoAllowlist != nil {
			listID = aws.ToString(r.FirewallRuleType.AutoAllowlist.AutoAllowlistFirewallDomainListId)
			assert.Equal(t, "COMPLETE", aws.ToString(r.Status))
			assert.Equal(t, int32(24), aws.ToInt32(r.FirewallRuleType.AutoAllowlist.InitialDataTimeframeHours))
		}
	}

	require.NotEmpty(t, listID)

	got := ae.observed(t, tpid, &types.ListFirewallRuleDomainsQueryOptions{DomainNameFilter: aws.String("bad")})
	require.Len(t, got, 1)
	assert.Equal(t, types.FirewallDomainStatusObserved, got[0].DomainStatus)
	assert.Equal(t, int64(3), aws.ToInt64(got[0].TotalRequests))
	assert.Equal(t, int64(3), aws.ToInt64(got[0].Last24HourRequests))
	assert.Equal(t, autoBaseTime().Format(time.RFC3339), aws.ToString(got[0].AddedTime))

	_, err = ae.client.UpdateFirewallDomains(t.Context(), &route53resolversdk.UpdateFirewallDomainsInput{
		FirewallDomainListId: aws.String(listID),
		Operation:            types.FirewallDomainUpdateOperationAdd,
		Domains:              []string{"bad.example"},
	})
	require.NoError(t, err)

	ae.at(autoBaseTime().Add(25 * time.Hour))
	resp := ae.ask(vpc1Client, "bad.example", dns.TypeA)
	assert.Equal(t, []string{localMarker}, answerIPs(resp))

	allowed := ae.observed(t, tpid, &types.ListFirewallRuleDomainsQueryOptions{
		DomainStatus: types.FirewallDomainStatusFilterAllowed,
	})
	require.Len(t, allowed, 1)
	assert.Equal(t, int64(4), aws.ToInt64(allowed[0].TotalRequests))
	assert.Equal(t, int64(1), aws.ToInt64(allowed[0].Last24HourRequests))

	managed, err := ae.client.ListFirewallRuleDomains(t.Context(), &route53resolversdk.ListFirewallRuleDomainsInput{
		FirewallRuleGroupId: aws.String(ae.groupID), FirewallDomainListId: aws.String(listID),
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"bad.example"}, domainNames(managed.Domains))

	_, err = ae.client.UpdateFirewallDomains(t.Context(), &route53resolversdk.UpdateFirewallDomainsInput{
		FirewallDomainListId: aws.String(listID),
		Operation:            types.FirewallDomainUpdateOperationDeny,
		Domains:              []string{"other.example"},
	})
	require.NoError(t, err)

	denied := ae.observed(t, tpid, &types.ListFirewallRuleDomainsQueryOptions{
		DomainStatus: types.FirewallDomainStatusFilterDenied,
	})
	assert.Equal(t, []string{"other.example"}, domainNames(denied))

	_, err = ae.client.UpdateFirewallDomains(t.Context(), &route53resolversdk.UpdateFirewallDomainsInput{
		FirewallDomainListId: aws.String(listID),
		Operation:            types.FirewallDomainUpdateOperationRemove,
		Domains:              []string{"bad.example"},
	})
	require.NoError(t, err)

	back := ae.observed(t, tpid, nil)
	assert.Equal(t, []string{"bad.example"}, domainNames(back))

	list, err := ae.client.GetFirewallDomainList(t.Context(), &route53resolversdk.GetFirewallDomainListInput{
		FirewallDomainListId: aws.String(listID),
	})
	require.NoError(t, err)
	assert.Equal(t, types.DomainListTypeAutoallowlist, list.FirewallDomainList.ManagedListType)
	assert.Equal(t, "AutoAllowlist - auto", aws.ToString(list.FirewallDomainList.Name))
	assert.Equal(t, int32(0), aws.ToInt32(list.FirewallDomainList.DomainCount))

	lists, err := ae.client.ListFirewallDomainLists(t.Context(), &route53resolversdk.ListFirewallDomainListsInput{})
	require.NoError(t, err)

	var meta *types.FirewallDomainListMetadata

	for i := range lists.FirewallDomainLists {
		if aws.ToString(lists.FirewallDomainLists[i].Id) == listID {
			meta = &lists.FirewallDomainLists[i]
		}
	}

	require.NotNil(t, meta)
	assert.Equal(t, ae.groupID, aws.ToString(meta.FirewallRuleGroupId))
	assert.Equal(t, tpid, aws.ToString(meta.FirewallThreatProtectionId))
	assert.Equal(t, types.FirewallDomainListStatusComplete, meta.Status)
}

func TestAutoAllowlist_LookbackSeed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		want  map[string][2]int64
		name  string
		hours int32
	}{
		{name: "one hour", hours: 1, want: map[string][2]int64{}},
		{name: "one day", hours: 24, want: map[string][2]int64{"recent.example": {2, 2}}},
		{
			name: "two days", hours: 48,
			want: map[string][2]int64{"recent.example": {2, 2}, "old.example": {1, 0}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ae := newAutoEnv(t)
			ae.associate(t)

			ae.at(autoBaseTime().Add(-30 * time.Hour))
			ae.ask(vpc1Client, "old.example", dns.TypeA)
			ae.at(autoBaseTime().Add(-2 * time.Hour))
			ae.ask(vpc1Client, "recent.example", dns.TypeA)
			ae.ask(vpc1Client, "recent.example", dns.TypeAAAA)
			ae.ask(vpc2Client, "other-vpc.example", dns.TypeA)
			ae.at(autoBaseTime())

			rule := ae.autoRule(t, tc.hours)
			got := ae.observed(t, aws.ToString(rule.FirewallThreatProtectionId), nil)

			counts := map[string][2]int64{}
			for _, d := range got {
				counts[aws.ToString(d.DomainName)] = [2]int64{
					aws.ToInt64(d.TotalRequests),
					aws.ToInt64(d.Last24HourRequests),
				}
			}

			assert.Equal(t, tc.want, counts)
		})
	}
}

func TestAutoAllowlist_Validation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		mutate   func(in *route53resolversdk.CreateFirewallRuleInput)
		name     string
		wantCode string
	}{
		{
			name: "hours zero", wantCode: "ValidationException",
			mutate: func(in *route53resolversdk.CreateFirewallRuleInput) {
				in.FirewallRuleType.AutoAllowlist.InitialDataTimeframeHours = aws.Int32(0)
			},
		},
		{
			name: "hours too large", wantCode: "ValidationException",
			mutate: func(in *route53resolversdk.CreateFirewallRuleInput) {
				in.FirewallRuleType.AutoAllowlist.InitialDataTimeframeHours = aws.Int32(169)
			},
		},
		{
			name: "block action", wantCode: "ValidationException",
			mutate: func(in *route53resolversdk.CreateFirewallRuleInput) { in.Action = types.ActionBlock },
		},
		{
			name: "qtype set", wantCode: "ValidationException",
			mutate: func(in *route53resolversdk.CreateFirewallRuleInput) { in.Qtype = aws.String("A") },
		},
		{
			name: "domain list set", wantCode: "ValidationException",
			mutate: func(in *route53resolversdk.CreateFirewallRuleInput) {
				in.FirewallDomainListId = aws.String("rslvr-fdl-x")
			},
		},
		{
			name: "missing import list", wantCode: "ResourceNotFoundException",
			mutate: func(in *route53resolversdk.CreateFirewallRuleInput) {
				in.FirewallRuleType.AutoAllowlist.ImportFromFirewallDomainListId = aws.String("rslvr-fdl-missing")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ae := newAutoEnv(t)
			in := autoInput(ae.groupID, &types.AutoAllowlistConfig{InitialDataTimeframeHours: aws.Int32(24)})
			tc.mutate(in)

			_, err := ae.client.CreateFirewallRule(t.Context(), in)
			require.Error(t, err)
			assert.Equal(t, tc.wantCode, errCode(err))
		})
	}

	t.Run("second rule in group", func(t *testing.T) {
		t.Parallel()

		ae := newAutoEnv(t)
		ae.autoRule(t, 24)

		in := autoInput(ae.groupID, &types.AutoAllowlistConfig{InitialDataTimeframeHours: aws.Int32(24)})
		in.Priority = aws.Int32(30)

		_, err := ae.client.CreateFirewallRule(t.Context(), in)
		assert.Equal(t, "ValidationException", errCode(err))
	})
}

func TestListFirewallRuleDomains_Errors(t *testing.T) {
	t.Parallel()

	ae := newAutoEnv(t)
	rule := ae.autoRule(t, 24)
	tpid := aws.ToString(rule.FirewallThreatProtectionId)
	listID := aws.ToString(rule.FirewallRuleType.AutoAllowlist.AutoAllowlistFirewallDomainListId)

	tests := []struct {
		in       route53resolversdk.ListFirewallRuleDomainsInput
		name     string
		wantCode string
	}{
		{
			name: "unknown group",
			in: route53resolversdk.ListFirewallRuleDomainsInput{
				FirewallRuleGroupId: aws.String("nope"), FirewallThreatProtectionId: aws.String(tpid),
			},
			wantCode: "ResourceNotFoundException",
		},
		{
			name: "unknown rule",
			in: route53resolversdk.ListFirewallRuleDomainsInput{
				FirewallRuleGroupId: aws.String(ae.groupID), FirewallThreatProtectionId: aws.String("rslvr-ftp-x"),
			},
			wantCode: "ResourceNotFoundException",
		},
		{
			name:     "neither id",
			in:       route53resolversdk.ListFirewallRuleDomainsInput{FirewallRuleGroupId: aws.String(ae.groupID)},
			wantCode: "ValidationException",
		},
		{
			name: "both ids",
			in: route53resolversdk.ListFirewallRuleDomainsInput{
				FirewallRuleGroupId: aws.String(
					ae.groupID,
				), FirewallThreatProtectionId: aws.String(tpid), FirewallDomainListId: aws.String(listID),
			},
			wantCode: "ValidationException",
		},
		{
			name: "bad sort",
			in: route53resolversdk.ListFirewallRuleDomainsInput{
				FirewallRuleGroupId: aws.String(ae.groupID), FirewallThreatProtectionId: aws.String(tpid),
				QueryOptions: &types.ListFirewallRuleDomainsQueryOptions{SortBy: "BOGUS"},
			},
			wantCode: "ValidationException",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := ae.client.ListFirewallRuleDomains(t.Context(), &tc.in)
			assert.Equal(t, tc.wantCode, errCode(err))
		})
	}
}

func TestAutoAllowlist_ManagedListRules(t *testing.T) {
	t.Parallel()

	ae := newAutoEnv(t)
	rule := ae.autoRule(t, 24)
	listID := aws.ToString(rule.FirewallRuleType.AutoAllowlist.AutoAllowlistFirewallDomainListId)

	plain, err := ae.b.CreateFirewallDomainList(t.Context(), "plain", "")
	require.NoError(t, err)

	tests := []struct {
		call     func() error
		name     string
		wantCode string
	}{
		{
			name: "delete managed list", wantCode: "ConflictException",
			call: func() error {
				_, e := ae.client.DeleteFirewallDomainList(
					t.Context(),
					&route53resolversdk.DeleteFirewallDomainListInput{
						FirewallDomainListId: aws.String(listID),
					},
				)

				return e
			},
		},
		{
			name: "replace on managed list", wantCode: "ValidationException",
			call: func() error {
				_, e := ae.client.UpdateFirewallDomains(t.Context(), &route53resolversdk.UpdateFirewallDomainsInput{
					FirewallDomainListId: aws.String(listID), Operation: types.FirewallDomainUpdateOperationReplace,
					Domains: []string{"a.example"},
				})

				return e
			},
		},
		{
			name: "import on managed list", wantCode: "ValidationException",
			call: func() error {
				_, e := ae.client.ImportFirewallDomains(t.Context(), &route53resolversdk.ImportFirewallDomainsInput{
					FirewallDomainListId: aws.String(listID), Operation: types.FirewallDomainImportOperationReplace,
					DomainFileUrl: aws.String("s3://bucket/key"),
				})

				return e
			},
		},
		{
			name: "deny on plain list", wantCode: "ValidationException",
			call: func() error {
				_, e := ae.client.UpdateFirewallDomains(t.Context(), &route53resolversdk.UpdateFirewallDomainsInput{
					FirewallDomainListId: aws.String(plain.ID), Operation: types.FirewallDomainUpdateOperationDeny,
					Domains: []string{"a.example"},
				})

				return e
			},
		},
		{
			name: "list rule domains on plain rule", wantCode: "ResourceNotFoundException",
			call: func() error {
				_, e := ae.client.ListFirewallRuleDomains(t.Context(), &route53resolversdk.ListFirewallRuleDomainsInput{
					FirewallRuleGroupId: aws.String(ae.groupID), FirewallDomainListId: aws.String(plain.ID),
				})

				return e
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.wantCode, errCode(tc.call()))
		})
	}
}

func TestAutoAllowlist_RenameDeletePersist(t *testing.T) {
	t.Parallel()

	ae := newAutoEnv(t)
	ae.blockRule(t, "bad.example")
	ae.associate(t)

	rule := ae.autoRule(t, 24)
	tpid := aws.ToString(rule.FirewallThreatProtectionId)
	listID := aws.ToString(rule.FirewallRuleType.AutoAllowlist.AutoAllowlistFirewallDomainListId)

	ae.ask(vpc1Client, "bad.example", dns.TypeA)

	snap := ae.b.Snapshot(t.Context())
	fresh := route53resolver.NewInMemoryBackend(testAccount, testRegion)
	require.NoError(t, fresh.Restore(t.Context(), snap))

	rows, err := fresh.ListFirewallRuleDomains(t.Context(), route53resolver.ListFirewallRuleDomainsParams{
		FirewallRuleGroupID: ae.groupID, FirewallThreatProtectionID: tpid,
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, "bad.example", rows[0].DomainName)

	upd, err := ae.client.UpdateFirewallRule(t.Context(), &route53resolversdk.UpdateFirewallRuleInput{
		FirewallRuleGroupId: aws.String(
			ae.groupID,
		), FirewallThreatProtectionId: aws.String(tpid), Name: aws.String("renamed"),
	})
	require.NoError(t, err)
	assert.Equal(t, "renamed", aws.ToString(upd.FirewallRule.Name))

	got, err := ae.client.GetFirewallDomainList(t.Context(), &route53resolversdk.GetFirewallDomainListInput{
		FirewallDomainListId: aws.String(listID),
	})
	require.NoError(t, err)
	assert.Equal(t, "AutoAllowlist - renamed", aws.ToString(got.FirewallDomainList.Name))

	_, err = ae.client.UpdateFirewallRule(t.Context(), &route53resolversdk.UpdateFirewallRuleInput{
		FirewallRuleGroupId: aws.String(
			ae.groupID,
		), FirewallThreatProtectionId: aws.String(tpid), Action: types.ActionBlock,
	})
	assert.Equal(t, "ValidationException", errCode(err))

	_, err = ae.client.DeleteFirewallRule(t.Context(), &route53resolversdk.DeleteFirewallRuleInput{
		FirewallRuleGroupId: aws.String(ae.groupID), FirewallThreatProtectionId: aws.String(tpid),
	})
	require.NoError(t, err)

	_, err = ae.client.GetFirewallDomainList(t.Context(), &route53resolversdk.GetFirewallDomainListInput{
		FirewallDomainListId: aws.String(listID),
	})
	assert.Equal(t, "ResourceNotFoundException", errCode(err))

	_, err = ae.client.ListFirewallRuleDomains(t.Context(), &route53resolversdk.ListFirewallRuleDomainsInput{
		FirewallRuleGroupId: aws.String(ae.groupID), FirewallThreatProtectionId: aws.String(tpid),
	})
	assert.Equal(t, "ResourceNotFoundException", errCode(err))
}

func TestAutoAllowlist_CreatingAndImport(t *testing.T) {
	t.Parallel()

	ae := newAutoEnv(t)
	ae.b.SetLifecycleDelay(time.Hour)

	ctx := context.Background()
	src, err := ae.b.CreateFirewallDomainList(ctx, "src", "")
	require.NoError(t, err)

	_, err = ae.b.UpdateFirewallDomains(ctx, src.ID, "ADD", []string{"keep.example", "*.wild.example"})
	require.NoError(t, err)

	out, err := ae.client.CreateFirewallRule(t.Context(), autoInput(ae.groupID, &types.AutoAllowlistConfig{
		InitialDataTimeframeHours: aws.Int32(24), ImportFromFirewallDomainListId: aws.String(src.ID),
	}))
	require.NoError(t, err)
	assert.Equal(t, "CREATING", aws.ToString(out.FirewallRule.Status))

	tpid := aws.ToString(out.FirewallRule.FirewallThreatProtectionId)
	listID := aws.ToString(out.FirewallRule.FirewallRuleType.AutoAllowlist.AutoAllowlistFirewallDomainListId)

	_, err = ae.client.UpdateFirewallRule(t.Context(), &route53resolversdk.UpdateFirewallRuleInput{
		FirewallRuleGroupId: aws.String(
			ae.groupID,
		), FirewallThreatProtectionId: aws.String(tpid), Priority: aws.Int32(5),
	})
	assert.Equal(t, "ConflictException", errCode(err))

	status := func() types.FirewallDomainListStatus {
		lists, e := ae.client.ListFirewallDomainLists(t.Context(), &route53resolversdk.ListFirewallDomainListsInput{})
		require.NoError(t, e)

		for _, l := range lists.FirewallDomainLists {
			if aws.ToString(l.Id) == listID {
				return l.Status
			}
		}

		return ""
	}
	assert.Equal(t, types.FirewallDomainListStatusImporting, status())

	managed, err := ae.client.ListFirewallRuleDomains(t.Context(), &route53resolversdk.ListFirewallRuleDomainsInput{
		FirewallRuleGroupId: aws.String(ae.groupID), FirewallDomainListId: aws.String(listID),
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"keep.example", "*.wild.example"}, domainNames(managed.Domains))

	_, err = ae.client.DeleteFirewallDomainList(t.Context(), &route53resolversdk.DeleteFirewallDomainListInput{
		FirewallDomainListId: aws.String(src.ID),
	})
	require.NoError(t, err)
	assert.Equal(t, types.FirewallDomainListStatusCompleteImportFailed, status())

	ae.at(autoBaseTime().Add(2 * time.Hour))

	_, err = ae.client.UpdateFirewallRule(t.Context(), &route53resolversdk.UpdateFirewallRuleInput{
		FirewallRuleGroupId: aws.String(
			ae.groupID,
		), FirewallThreatProtectionId: aws.String(tpid), Priority: aws.Int32(5),
	})
	require.NoError(t, err)

	rules, err := ae.client.ListFirewallRules(t.Context(), &route53resolversdk.ListFirewallRulesInput{
		FirewallRuleGroupId: aws.String(ae.groupID),
	})
	require.NoError(t, err)
	require.Len(t, rules.FirewallRules, 1)
	assert.Equal(t, "COMPLETE", aws.ToString(rules.FirewallRules[0].Status))
}

func TestListFirewallRuleDomains_Pagination(t *testing.T) {
	t.Parallel()

	ae := newAutoEnv(t)
	ae.blockRule(t, "a.example", "b.example", "c.example")
	ae.associate(t)

	rule := ae.autoRule(t, 24)
	tpid := aws.ToString(rule.FirewallThreatProtectionId)

	for _, n := range []string{"a.example", "b.example", "c.example"} {
		ae.ask(vpc1Client, n, dns.TypeA)
	}

	var all []string

	var token *string

	for range 5 {
		out, err := ae.client.ListFirewallRuleDomains(t.Context(), &route53resolversdk.ListFirewallRuleDomainsInput{
			FirewallRuleGroupId: aws.String(ae.groupID), FirewallThreatProtectionId: aws.String(tpid),
			MaxResults: aws.Int32(2), NextToken: token,
		})
		require.NoError(t, err)

		all = append(all, domainNames(out.Domains)...)

		if token = out.NextToken; token == nil {
			break
		}
	}

	assert.Equal(t, []string{"a.example", "b.example", "c.example"}, all)
}
