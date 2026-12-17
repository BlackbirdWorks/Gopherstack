package route53resolver

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	managedListTypeAutoAllowlist = "AUTOALLOWLIST"

	domainStatusObserved = "OBSERVED"
	domainStatusAllowed  = "ALLOWED"
	domainStatusDenied   = "DENIED"

	ruleStatusCreating = "CREATING"

	listStatusImporting     = "IMPORTING"
	listStatusImportFailed  = "COMPLETE_IMPORT_FAILED"
	autoAllowlistNamePrefix = "AutoAllowlist - "
	autoAllowlistMaxName    = 64

	autoAllowlistMinHours = 1
	autoAllowlistMaxHours = 168

	sortByTimeAdded     = "TIME_ADDED"
	sortByDailyTotal    = "DAILY_TOTAL"
	sortByTotalRequests = "TOTAL_REQUESTS"
	sortOrderAsc        = "ASC"
	sortOrderDesc       = "DESC"

	dailyWindowHours      = 24
	historyRetentionHours = 168
	historyMaxNamesPerVPC = 10000
	secondsPerHour        = 3600
)

type hourCount struct {
	Hour  int64 `json:"hour"`
	Count int64 `json:"count"`
}

// AutoAllowlistDomain is a domain observed for one AutoAllowlist rule.
type AutoAllowlistDomain struct {
	AddedTime          time.Time   `json:"addedTime"`
	Region             string      `json:"region"`
	ThreatProtectionID string      `json:"threatProtectionId"`
	Domain             string      `json:"domain"`
	Status             string      `json:"status"`
	Hourly             []hourCount `json:"hourly,omitempty"`
	TotalRequests      int64       `json:"totalRequests"`
}

// FirewallRuleDomain is one ListFirewallRuleDomains result row.
type FirewallRuleDomain struct {
	AddedTime          time.Time
	DomainName         string
	DomainStatus       string
	Last24HourRequests int64
	TotalRequests      int64
}

// AutoAllowlistParams are the AutoAllowlistConfig members a caller may set on create.
type AutoAllowlistParams struct {
	ImportFromFirewallDomainListID string
	InitialDataTimeframeHours      int32
}

// ListFirewallRuleDomainsParams carries the ListFirewallRuleDomains request.
type ListFirewallRuleDomainsParams struct {
	FirewallRuleGroupID        string
	FirewallDomainListID       string
	FirewallThreatProtectionID string
	DomainNameFilter           string
	DomainStatus               string
	SortBy                     string
	SortOrder                  string
}

func autoAllowlistDomainKey(v *AutoAllowlistDomain) string {
	return regionalKey(v.Region, v.ThreatProtectionID+"|"+v.Domain)
}

func autoAllowlistDomainRuleKey(v *AutoAllowlistDomain) string {
	return regionalKey(v.Region, v.ThreatProtectionID)
}

func bumpBucket(h []hourCount, hour, n int64) []hourCount {
	i, found := slices.BinarySearchFunc(h, hour, func(e hourCount, t int64) int { return cmp.Compare(e.Hour, t) })
	if found {
		h[i].Count += n

		return h
	}

	return slices.Insert(h, i, hourCount{Hour: hour, Count: n})
}

func trimBuckets(h []hourCount, cutoff int64) []hourCount {
	i, _ := slices.BinarySearchFunc(h, cutoff, func(e hourCount, t int64) int { return cmp.Compare(e.Hour, t+1) })

	return h[i:]
}

func (d *AutoAllowlistDomain) add(hour, n, nowHour int64) {
	d.TotalRequests += n
	if hour > nowHour-dailyWindowHours {
		d.Hourly = bumpBucket(trimBuckets(d.Hourly, nowHour-dailyWindowHours), hour, n)
	}
}

func (d *AutoAllowlistDomain) last24(nowHour int64) int64 {
	var sum int64

	for _, hc := range d.Hourly {
		if hc.Hour > nowHour-dailyWindowHours {
			sum += hc.Count
		}
	}

	return sum
}

func hourOf(t time.Time) int64 { return t.Unix() / secondsPerHour }

func autoAllowlistListName(ruleName string) string {
	name := autoAllowlistNamePrefix + ruleName
	if len(name) > autoAllowlistMaxName {
		name = name[:autoAllowlistMaxName]
	}

	return name
}

func (b *InMemoryBackend) ruleView(r *FirewallRule) *FirewallRule {
	cp := *r
	if r.AutoAllowlistDomainListID != "" {
		cp.Status = statusComplete
		if !r.creatingUntil.IsZero() && b.now().Before(r.creatingUntil) {
			cp.Status = ruleStatusCreating
		}
	}

	return &cp
}

func (b *InMemoryBackend) domainListView(dl *FirewallDomainList) *FirewallDomainList {
	cp := cloneFirewallDomainList(dl)
	if dl.ManagedListType == managedListTypeAutoAllowlist && dl.Status == statusComplete &&
		!dl.importUntil.IsZero() && b.now().Before(dl.importUntil) {
		cp.Status = listStatusImporting
	}

	return cp
}

func validateAutoAllowlistShape(p CreateFirewallRuleParams) error {
	a := p.AutoAllowlist
	if a.InitialDataTimeframeHours < autoAllowlistMinHours || a.InitialDataTimeframeHours > autoAllowlistMaxHours {
		return fmt.Errorf(
			"%w: InitialDataTimeframeHours must be between %d and %d",
			ErrBatchValidation, autoAllowlistMinHours, autoAllowlistMaxHours,
		)
	}

	if p.Action != firewallActionAllow {
		return fmt.Errorf("%w: an AutoAllowlist rule must use the %s action", ErrBatchValidation, firewallActionAllow)
	}

	for field, v := range map[string]string{
		"Qtype":                           p.Qtype,
		"FirewallDomainRedirectionAction": p.FirewallDomainRedirectionAction,
		"BlockResponse":                   p.BlockResponse,
		"BlockOverrideDomain":             p.BlockOverrideDomain,
		"BlockOverrideDnsType":            p.BlockOverrideDNSType,
		"ConfidenceThreshold":             p.ConfidenceThreshold,
	} {
		if v != "" {
			return fmt.Errorf("%w: %s can't be set on an AutoAllowlist rule", ErrBatchValidation, field)
		}
	}

	if p.BlockOverrideTTL != 0 {
		return fmt.Errorf("%w: BlockOverrideTtl can't be set on an AutoAllowlist rule", ErrBatchValidation)
	}

	if p.FirewallDomainListID != "" || p.DNSThreatProtection != "" {
		return fmt.Errorf(
			"%w: AutoAllowlist is mutually exclusive with FirewallDomainListId and DnsThreatProtection",
			ErrBatchValidation,
		)
	}

	return nil
}

func (b *InMemoryBackend) validateAutoAllowlistCreate(
	region string, p CreateFirewallRuleParams, regionRules []*FirewallRule,
) error {
	if err := validateAutoAllowlistShape(p); err != nil {
		return err
	}

	for _, r := range regionRules {
		if r.FirewallRuleGroupID == p.FirewallRuleGroupID && r.AutoAllowlistDomainListID != "" {
			return fmt.Errorf(
				"%w: firewall rule group %s already contains an AutoAllowlist rule",
				ErrBatchValidation, p.FirewallRuleGroupID,
			)
		}
	}

	src := p.AutoAllowlist.ImportFromFirewallDomainListID
	if src == "" {
		return nil
	}

	dl, ok := b.firewallDomainLists.Get(regionalKey(region, src))
	if !ok {
		return fmt.Errorf("%w: firewall domain list %s not found", ErrNotFound, src)
	}

	if dl.ManagedListType != "" || dl.ManagedOwnerName != "" {
		return fmt.Errorf("%w: ImportFromFirewallDomainListId can't be a managed domain list", ErrBatchValidation)
	}

	if b.domainListView(dl).Status != statusComplete {
		return fmt.Errorf("%w: domain list %s must be in %s status", ErrBatchValidation, src, statusComplete)
	}

	return nil
}

func (b *InMemoryBackend) attachAutoAllowlistLocked(region string, rule *FirewallRule, a *AutoAllowlistParams) {
	now := currentTime()
	id := awsid.New("rslvr-fdl-")
	dl := &FirewallDomainList{
		ID:                         id,
		ARN:                        arn.Build("route53resolver", region, b.accountID, "firewall-domain-list/"+id),
		Name:                       autoAllowlistListName(rule.Name),
		Status:                     statusComplete,
		ManagedListType:            managedListTypeAutoAllowlist,
		FirewallRuleGroupID:        rule.FirewallRuleGroupID,
		FirewallThreatProtectionID: rule.FirewallThreatProtectionID,
		CreationTime:               now,
		ModificationTime:           now,
		Region:                     region,
	}
	deadline := b.transitionDeadline()

	if src, ok := b.firewallDomainLists.Get(regionalKey(region, a.ImportFromFirewallDomainListID)); ok {
		dl.ImportFromListID = src.ID
		dl.importUntil = deadline

		for _, d := range src.Domains {
			dl.Domains = appendUniqueDomain(dl.Domains, normDomain(d))
		}

		dl.DomainCount = domainCount(dl.Domains)
	}

	b.firewallDomainLists.Put(dl)

	rule.AutoAllowlistDomainListID = id
	rule.AutoAllowlistInitialHours = a.InitialDataTimeframeHours
	rule.AutoAllowlistImportFromListID = a.ImportFromFirewallDomainListID
	rule.creatingUntil = deadline

	t := b.now()
	for _, d := range dl.Domains {
		b.setDomainStatusLocked(region, rule.FirewallThreatProtectionID, d, domainStatusAllowed, t)
	}

	b.seedAutoAllowlistLocked(region, rule, t)
}

func appendUniqueDomain(domains []string, d string) []string {
	if d == "" || slices.Contains(domains, d) {
		return domains
	}

	return append(domains, d)
}

func (b *InMemoryBackend) domainEntryLocked(region, tpid, domain string) (*AutoAllowlistDomain, bool) {
	return b.autoAllowlistDomains.Get(autoAllowlistDomainKey(
		&AutoAllowlistDomain{Region: region, ThreatProtectionID: tpid, Domain: domain},
	))
}

func (b *InMemoryBackend) ensureDomainLocked(
	region, tpid, domain, status string, now time.Time,
) *AutoAllowlistDomain {
	if e, ok := b.domainEntryLocked(region, tpid, domain); ok {
		return e
	}

	e := &AutoAllowlistDomain{
		Region: region, ThreatProtectionID: tpid, Domain: domain, Status: status, AddedTime: now,
	}
	b.autoAllowlistDomains.Put(e)

	return e
}

func (b *InMemoryBackend) setDomainStatusLocked(region, tpid, domain, status string, now time.Time) {
	b.ensureDomainLocked(region, tpid, domain, status, now).Status = status
}

func (b *InMemoryBackend) seedAutoAllowlistLocked(region string, rule *FirewallRule, now time.Time) {
	nowHour := hourOf(now)
	cutoff := nowHour - int64(rule.AutoAllowlistInitialHours)

	for _, a := range b.firewallRuleGroupAssociationsByRegion.Get(region) {
		if a.FirewallRuleGroupID != rule.FirewallRuleGroupID || a.Status != statusComplete {
			continue
		}

		for name, buckets := range b.queryHistory[regionalKey(region, a.VpcID)] {
			for _, hc := range buckets {
				if hc.Hour <= cutoff {
					continue
				}

				e := b.ensureDomainLocked(region, rule.FirewallThreatProtectionID, name, domainStatusObserved, now)
				e.add(hc.Hour, hc.Count, nowHour)
			}
		}
	}
}

func (b *InMemoryBackend) recordQueryLocked(region, vpcID, name string, hour int64) {
	key := regionalKey(region, vpcID)

	names := b.queryHistory[key]
	if names == nil {
		names = make(map[string][]hourCount)
		b.queryHistory[key] = names
	}

	h, seen := names[name]
	if !seen && len(names) >= historyMaxNamesPerVPC {
		return
	}

	names[name] = bumpBucket(trimBuckets(h, hour-historyRetentionHours), hour, 1)
}

// observeFirewallQuery records a VPC query in the look-back history and feeds
// the AutoAllowlist rules of the rule groups associated with that VPC.
func (b *InMemoryBackend) observeFirewallQuery(ctx context.Context, vpcID, name string, blocked bool) {
	b.mu.Lock("observeFirewallQuery")
	defer b.mu.Unlock()

	region := getRegion(ctx, b.region)
	now := b.now()
	hour := hourOf(now)

	b.recordQueryLocked(region, vpcID, name, hour)

	for _, a := range b.firewallRuleGroupAssociationsByRegion.Get(region) {
		if a.VpcID != vpcID || a.Status != statusComplete {
			continue
		}

		for _, r := range b.firewallRulesByRegion.Get(region) {
			if r.FirewallRuleGroupID == a.FirewallRuleGroupID && r.AutoAllowlistDomainListID != "" {
				b.observeRuleLocked(region, r, name, blocked, now)
			}
		}
	}
}

func (b *InMemoryBackend) observeRuleLocked(region string, r *FirewallRule, name string, blocked bool, now time.Time) {
	tpid := r.FirewallThreatProtectionID
	hour := hourOf(now)

	var e *AutoAllowlistDomain

	switch existing, ok := b.domainEntryLocked(region, tpid, name); {
	case blocked:
		e = b.ensureDomainLocked(region, tpid, name, domainStatusObserved, now)
	case ok:
		e = existing
		e.Status = domainStatusAllowed
	default:
		list, found := b.firewallDomainLists.Get(regionalKey(region, r.AutoAllowlistDomainListID))
		if !found || !domainListMatches(list.Domains, name) {
			return
		}

		e = b.ensureDomainLocked(region, tpid, name, domainStatusAllowed, now)
	}

	e.add(hour, 1, hour)
}

func (b *InMemoryBackend) deleteAutoAllowlistLocked(region string, rule *FirewallRule) {
	if rule.AutoAllowlistDomainListID == "" {
		return
	}

	if dl, ok := b.firewallDomainLists.Get(regionalKey(region, rule.AutoAllowlistDomainListID)); ok {
		delete(b.tagsStore(region), dl.ARN)
		b.firewallDomainLists.Delete(regionalKey(region, dl.ID))
	}

	ruleKey := regionalKey(region, rule.FirewallThreatProtectionID)
	for _, e := range slices.Clone(b.autoAllowlistDomainsByRule.Get(ruleKey)) {
		b.autoAllowlistDomains.Delete(autoAllowlistDomainKey(e))
	}
}

func (b *InMemoryBackend) renameAutoAllowlistLocked(region string, rule *FirewallRule) {
	if rule.AutoAllowlistDomainListID == "" {
		return
	}

	if dl, ok := b.firewallDomainLists.Get(regionalKey(region, rule.AutoAllowlistDomainListID)); ok {
		dl.Name = autoAllowlistListName(rule.Name)
		dl.ModificationTime = currentTime()
	}
}

func (b *InMemoryBackend) validateAutoAllowlistUpdate(rule *FirewallRule, p UpdateFirewallRuleParams) error {
	if !rule.creatingUntil.IsZero() && b.now().Before(rule.creatingUntil) {
		return fmt.Errorf(
			"%w: the AutoAllowlist rule is in %s status and can't be updated",
			ErrConflict,
			ruleStatusCreating,
		)
	}

	if p.Action != "" && p.Action != firewallActionAllow {
		return fmt.Errorf("%w: an AutoAllowlist rule must use the %s action", ErrBatchValidation, firewallActionAllow)
	}

	for field, v := range map[string]string{
		"Qtype":                           p.Qtype,
		"FirewallDomainRedirectionAction": p.FirewallDomainRedirectionAction,
		"BlockResponse":                   p.BlockResponse,
		"BlockOverrideDomain":             p.BlockOverrideDomain,
		"BlockOverrideDnsType":            p.BlockOverrideDNSType,
		"ConfidenceThreshold":             p.ConfidenceThreshold,
		"DnsThreatProtection":             p.DNSThreatProtection,
	} {
		if v != "" {
			return fmt.Errorf("%w: %s can't be set on an AutoAllowlist rule", ErrBatchValidation, field)
		}
	}

	if p.BlockOverrideTTL != 0 {
		return fmt.Errorf("%w: BlockOverrideTtl can't be set on an AutoAllowlist rule", ErrBatchValidation)
	}

	return nil
}

func (b *InMemoryBackend) failPendingImportsLocked(region, sourceID string) {
	for _, dl := range b.firewallDomainListsByRegion.Get(region) {
		if dl.ImportFromListID != sourceID || dl.importUntil.IsZero() || !b.now().Before(dl.importUntil) {
			continue
		}

		for _, d := range dl.Domains {
			if e, ok := b.domainEntryLocked(region, dl.FirewallThreatProtectionID, d); ok && e.TotalRequests == 0 {
				b.autoAllowlistDomains.Delete(autoAllowlistDomainKey(e))
			}
		}

		dl.Domains = nil
		dl.DomainCount = 0
		dl.Status = listStatusImportFailed
		dl.importUntil = time.Time{}
		dl.ModificationTime = currentTime()
	}
}

func (b *InMemoryBackend) updateAutoAllowlistDomainsLocked(
	region string, dl *FirewallDomainList, operation string, domains []string,
) (*FirewallDomainList, error) {
	switch operation {
	case domainUpdateOpAdd, domainUpdateOpRemove, domainUpdateOpDeny:
	default:
		return nil, fmt.Errorf(
			"%w: Operation must be %s, %s, or %s for an AutoAllowlist managed domain list",
			ErrBatchValidation, domainUpdateOpAdd, domainUpdateOpRemove, domainUpdateOpDeny,
		)
	}

	now := b.now()
	tpid := dl.FirewallThreatProtectionID

	for _, raw := range domains {
		d := normDomain(raw)
		if d == "" {
			continue
		}

		switch operation {
		case domainUpdateOpAdd:
			dl.Domains = appendUniqueDomain(dl.Domains, d)
			b.setDomainStatusLocked(region, tpid, d, domainStatusAllowed, now)
		case domainUpdateOpDeny:
			dl.Domains = slices.DeleteFunc(dl.Domains, func(x string) bool { return normDomain(x) == d })
			b.setDomainStatusLocked(region, tpid, d, domainStatusDenied, now)
		default:
			b.removeFromManagedListLocked(region, dl, d)
		}
	}

	dl.DomainCount = domainCount(dl.Domains)
	dl.ModificationTime = currentTime()
	dl.Status = statusComplete
	dl.importUntil = time.Time{}

	return b.domainListView(dl), nil
}

func (b *InMemoryBackend) removeFromManagedListLocked(region string, dl *FirewallDomainList, d string) {
	before := len(dl.Domains)
	dl.Domains = slices.DeleteFunc(dl.Domains, func(x string) bool { return normDomain(x) == d })

	if len(dl.Domains) == before {
		return
	}

	if e, ok := b.domainEntryLocked(region, dl.FirewallThreatProtectionID, d); ok && !domainListMatches(dl.Domains, d) {
		e.Status = domainStatusObserved
	}
}

func validateListRuleDomainsParams(p ListFirewallRuleDomainsParams) error {
	if p.FirewallRuleGroupID == "" {
		return fmt.Errorf("%w: FirewallRuleGroupId is required", ErrBatchValidation)
	}

	if (p.FirewallDomainListID == "") == (p.FirewallThreatProtectionID == "") {
		return fmt.Errorf(
			"%w: specify exactly one of FirewallThreatProtectionId or FirewallDomainListId",
			ErrBatchValidation,
		)
	}

	enums := []struct {
		field, value string
		allowed      []string
	}{
		{"DomainStatus", p.DomainStatus, []string{domainStatusObserved, domainStatusAllowed, domainStatusDenied}},
		{"SortBy", p.SortBy, []string{sortByTimeAdded, sortByDailyTotal, sortByTotalRequests}},
		{"SortOrder", p.SortOrder, []string{sortOrderAsc, sortOrderDesc}},
	}
	for _, e := range enums {
		if e.value != "" && !slices.Contains(e.allowed, e.value) {
			return fmt.Errorf("%w: %s must be one of %s", ErrBatchValidation, e.field, strings.Join(e.allowed, ", "))
		}
	}

	return nil
}

// ListFirewallRuleDomains returns the observed domains of an AutoAllowlist rule,
// or the domains of its managed list, filtered and sorted per the query options.
func (b *InMemoryBackend) ListFirewallRuleDomains(
	ctx context.Context, p ListFirewallRuleDomainsParams,
) ([]FirewallRuleDomain, error) {
	if err := validateListRuleDomainsParams(p); err != nil {
		return nil, err
	}

	b.mu.RLock("ListFirewallRuleDomains")
	defer b.mu.RUnlock()

	region := getRegion(ctx, b.region)
	if _, ok := b.firewallRuleGroups.Get(regionalKey(region, p.FirewallRuleGroupID)); !ok {
		return nil, fmt.Errorf("%w: firewall rule group %s not found", ErrNotFound, p.FirewallRuleGroupID)
	}

	rule, ok := b.findAutoAllowlistRuleLocked(region, p)
	if !ok {
		return nil, fmt.Errorf(
			"%w: AutoAllowlist rule not found in firewall rule group %s", ErrNotFound, p.FirewallRuleGroupID,
		)
	}

	now := b.now()
	rows := b.ruleDomainRowsLocked(region, rule, p, hourOf(now))

	status := p.DomainStatus
	if status == "" && p.FirewallThreatProtectionID != "" {
		status = domainStatusObserved
	}

	filter := strings.ToLower(p.DomainNameFilter)
	rows = slices.DeleteFunc(rows, func(r FirewallRuleDomain) bool {
		return (status != "" && r.DomainStatus != status) || !strings.Contains(r.DomainName, filter)
	})

	sortRuleDomains(rows, p.SortBy, p.SortOrder)

	return rows, nil
}

func (b *InMemoryBackend) findAutoAllowlistRuleLocked(
	region string,
	p ListFirewallRuleDomainsParams,
) (*FirewallRule, bool) {
	for _, r := range b.firewallRulesByRegion.Get(region) {
		if r.FirewallRuleGroupID != p.FirewallRuleGroupID || r.AutoAllowlistDomainListID == "" {
			continue
		}

		if (p.FirewallThreatProtectionID != "" && r.FirewallThreatProtectionID == p.FirewallThreatProtectionID) ||
			(p.FirewallDomainListID != "" && r.AutoAllowlistDomainListID == p.FirewallDomainListID) {
			return r, true
		}
	}

	return nil, false
}

func (b *InMemoryBackend) ruleDomainRowsLocked(
	region string, rule *FirewallRule, p ListFirewallRuleDomainsParams, nowHour int64,
) []FirewallRuleDomain {
	tpid := rule.FirewallThreatProtectionID

	if p.FirewallThreatProtectionID != "" {
		entries := b.autoAllowlistDomainsByRule.Get(regionalKey(region, tpid))
		rows := make([]FirewallRuleDomain, 0, len(entries))

		for _, e := range entries {
			rows = append(rows, entryRow(e, nowHour))
		}

		return rows
	}

	dl, _ := b.firewallDomainLists.Get(regionalKey(region, rule.AutoAllowlistDomainListID))
	rows := make([]FirewallRuleDomain, 0, len(dl.Domains))

	for _, d := range dl.Domains {
		if e, ok := b.domainEntryLocked(region, tpid, normDomain(d)); ok {
			rows = append(rows, entryRow(e, nowHour))
		}
	}

	return rows
}

func entryRow(e *AutoAllowlistDomain, nowHour int64) FirewallRuleDomain {
	return FirewallRuleDomain{
		AddedTime:          e.AddedTime,
		DomainName:         e.Domain,
		DomainStatus:       e.Status,
		Last24HourRequests: e.last24(nowHour),
		TotalRequests:      e.TotalRequests,
	}
}

func sortRuleDomains(rows []FirewallRuleDomain, sortBy, order string) {
	key := func(r FirewallRuleDomain) int64 {
		switch sortBy {
		case sortByDailyTotal:
			return r.Last24HourRequests
		case sortByTotalRequests:
			return r.TotalRequests
		default:
			return r.AddedTime.UnixNano()
		}
	}
	desc := order != sortOrderAsc

	slices.SortFunc(rows, func(a, b FirewallRuleDomain) int {
		c := cmp.Compare(key(a), key(b))
		if desc {
			c = -c
		}

		return cmp.Or(c, strings.Compare(a.DomainName, b.DomainName))
	})
}
