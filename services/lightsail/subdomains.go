package lightsail

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/tags"
)

const (
	ResourceTypeSubdomain = "Subdomain"

	subdomainSuffix          = ".amazonlightsail.com"
	subdomainMaxLen          = 39
	subdomainMaxLabels       = 2
	subdomainQuota           = 30
	subdomainMaxReservations = 5
	subdomainReservationTTL  = 15 * time.Minute
	subdomainTransferWindow  = 24 * time.Hour

	subdomainStateCreating     = "CREATING"
	subdomainStateUnattached   = "UNATTACHED"
	subdomainStateAttaching    = "ATTACHING"
	subdomainStateAttached     = "ATTACHED"
	subdomainStateDetaching    = "DETACHING"
	subdomainStateTransferring = "TRANSFERRING"
	subdomainStateImplicit     = "IMPLICIT"
	subdomainStateCreateFailed = "CREATE_FAILED"

	subdomainActionAssociate    = "ASSOCIATE"
	subdomainActionDisassociate = "DISASSOCIATE"
	subdomainActionTransfer     = "TRANSFER"

	opTypeCreateSubdomain            = "CreateSubdomain"
	opTypeDeleteSubdomain            = "DeleteSubdomain"
	opTypeUpdateSubdomainAssociation = "UpdateSubdomainAssociation"
)

var (
	subdomainLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

	reservedSubdomainLabels = []string{ //nolint:gochecknoglobals // static lookup table
		"admin", "amazon", "api", "aws", "console", "ftp", "lightsail", "localhost", "mail", "root", "ssh", "www",
	}
)

// SubdomainResource is the distribution a subdomain is, or is becoming, attached to.
type SubdomainResource struct {
	AttachedAt time.Time
	Arn        string
	Name       string
}

// Subdomain is a Lightsail subdomain such as mysite or blog.mysite.
type Subdomain struct {
	CreatedAt      time.Time
	LastTransferAt time.Time
	Tags           *tags.Tags
	Location       ResourceLocation
	Attached       *SubdomainResource
	Attaching      *SubdomainResource
	Name           string
	Arn            string
	State          string
	Children       []*Subdomain `json:"-"`
}

// SubdomainReservation holds a top-level subdomain label for this account.
type SubdomainReservation struct {
	ExpiresAt time.Time
	Name      string
}

// SubdomainAvailability is the CheckSubdomainAvailability answer.
type SubdomainAvailability struct {
	ReservationExpiresAt time.Time
	SubdomainName        string
	Available            bool
}

func subdomainKeyFn(v *Subdomain) string                       { return v.Name }
func subdomainReservationKeyFn(v *SubdomainReservation) string { return v.Name }

func (s *Subdomain) clone() *Subdomain {
	cp := *s
	cp.Children = nil

	if s.Attached != nil {
		a := *s.Attached
		cp.Attached = &a
	}

	if s.Attaching != nil {
		a := *s.Attaching
		cp.Attaching = &a
	}

	return &cp
}

func subdomainParent(name string) string {
	_, parent, nested := strings.Cut(name, ".")
	if !nested {
		return ""
	}

	return parent
}

// SubdomainFqdn returns the web address of a subdomain.
func SubdomainFqdn(name string) string { return name + subdomainSuffix }

// SubdomainDepth is the number of labels in the subdomain name.
func SubdomainDepth(name string) int { return strings.Count(name, ".") + 1 }

func validateSubdomainName(name string) error {
	if name == "" || len(name) > subdomainMaxLen {
		return validationError("subdomainName must be 1 to 39 characters")
	}

	labels := strings.Split(name, ".")
	if len(labels) > subdomainMaxLabels {
		return validationError("subdomainName can have at most two labels, such as blog.mysite")
	}

	for _, l := range labels {
		if !subdomainLabelPattern.MatchString(l) {
			return validationError("each subdomainName label must use lowercase letters, numbers and hyphens, " +
				"and start and end with a letter or number")
		}

		if strings.HasPrefix(l, "xn--") {
			return validationError("subdomainName labels that start with xn-- are not supported")
		}
	}

	if slices.Contains(reservedSubdomainLabels, labels[len(labels)-1]) {
		return validationError("subdomainName " + name + " is reserved")
	}

	return nil
}

func topLevelSubdomain(name string) string {
	if parent := subdomainParent(name); parent != "" {
		return parent
	}

	return name
}

func (b *InMemoryBackend) activeReservationsLocked() []*SubdomainReservation {
	now := nowUTC()
	out := []*SubdomainReservation{}

	for _, r := range b.subdomainReservations.All() {
		if r.ExpiresAt.After(now) {
			out = append(out, r)
		} else {
			b.subdomainReservations.Delete(r.Name)
		}
	}

	return out
}

func (b *InMemoryBackend) subdomainTakenLocked(name string) bool {
	s, ok := b.subdomains.Get(name)

	return ok && s.State != subdomainStateImplicit
}

// CheckSubdomainAvailability reports whether a subdomain can be created, optionally holding it for 15 minutes.
func (b *InMemoryBackend) CheckSubdomainAvailability(name string, reserve bool) (SubdomainAvailability, error) {
	b.mu.Lock("CheckSubdomainAvailability")
	defer b.mu.Unlock()

	if err := validateSubdomainName(name); err != nil {
		return SubdomainAvailability{}, err
	}

	out := SubdomainAvailability{SubdomainName: name, Available: !b.subdomainTakenLocked(name)}
	if !out.Available || !reserve {
		return out, nil
	}

	top := topLevelSubdomain(name)

	active := b.activeReservationsLocked()
	if i := slices.IndexFunc(active, func(r *SubdomainReservation) bool { return r.Name == top }); i >= 0 {
		out.ReservationExpiresAt = active[i].ExpiresAt

		return out, nil
	}

	if len(active) >= subdomainMaxReservations {
		return SubdomainAvailability{}, validationError("you can have at most 5 active subdomain reservations")
	}

	r := &SubdomainReservation{Name: top, ExpiresAt: nowUTC().Add(subdomainReservationTTL)}
	b.subdomainReservations.Put(r)
	out.ReservationExpiresAt = r.ExpiresAt

	return out, nil
}

func (b *InMemoryBackend) quotaCountLocked() int {
	n := 0

	for _, s := range b.subdomains.All() {
		if s.State != subdomainStateImplicit {
			n++
		}
	}

	return n
}

func (b *InMemoryBackend) newSubdomainLocked(name string, userTags map[string]string) *Subdomain {
	s := &Subdomain{
		Name: name, Arn: b.regionalARN(ResourceTypeSubdomain, newUUID()), State: subdomainStateCreating,
		CreatedAt: nowUTC(), Location: b.resourceLocationLocked(ResourceTypeSubdomain),
		Tags: tags.New("lightsail.subdomain." + name + ".tags"),
	}
	s.Tags.Merge(userTags)

	return s
}

// CreateSubdomain creates a subdomain; a missing top-level parent is added in the IMPLICIT state.
func (b *InMemoryBackend) CreateSubdomain(name string, userTags map[string]string) (*Operation, *Subdomain, error) {
	b.mu.Lock("CreateSubdomain")
	defer b.mu.Unlock()

	if err := validateSubdomainName(name); err != nil {
		return nil, nil, err
	}

	if b.subdomainTakenLocked(name) {
		return nil, nil, validationError("subdomain " + name + " is not available")
	}

	if b.quotaCountLocked() >= subdomainQuota {
		return nil, nil, validationError("you can have at most 30 subdomains")
	}

	top := topLevelSubdomain(name)
	if top != name {
		if _, ok := b.subdomains.Get(top); !ok {
			parent := b.newSubdomainLocked(top, nil)
			parent.State = subdomainStateImplicit
			b.subdomains.Put(parent)
		}
	}

	var s *Subdomain

	if existing, ok := b.subdomains.Get(name); ok {
		existing.State = subdomainStateCreating
		existing.CreatedAt = nowUTC()
		existing.Tags.Merge(userTags)
		s = existing
	} else {
		s = b.newSubdomainLocked(name, userTags)
		b.subdomains.Put(s)
	}

	b.subdomainReservations.Delete(top)
	b.scheduleSubdomainStateLocked(name, subdomainStateCreating, subdomainStateUnattached)

	ops := b.newOperationsLocked(opTypeCreateSubdomain, ResourceTypeSubdomain, []string{name})

	return &ops[0], b.subdomainViewLocked(s), nil
}

func (b *InMemoryBackend) scheduleSubdomainStateLocked(name, from, to string) {
	b.work.After("SubdomainTransition", b.transitionDelay(), func() {
		b.mu.Lock("Subdomain-async-transition")
		defer b.mu.Unlock()

		s, ok := b.subdomains.Get(name)
		if !ok || s.State != from {
			return
		}

		s.State = to

		switch from {
		case subdomainStateAttaching, subdomainStateTransferring:
			s.Attached, s.Attaching = s.Attaching, nil
			if s.Attached != nil {
				s.Attached.AttachedAt = nowUTC()
			}
		case subdomainStateDetaching:
			s.Attached = nil
		}
	})
}

func (b *InMemoryBackend) subdomainViewLocked(s *Subdomain) *Subdomain {
	cp := s.clone()
	cp.Tags = s.Tags

	if SubdomainDepth(s.Name) == 1 {
		for _, c := range b.subdomains.All() {
			if subdomainParent(c.Name) == s.Name {
				cp.Children = append(cp.Children, c.clone())
				cp.Children[len(cp.Children)-1].Tags = c.Tags
			}
		}

		sort.Slice(cp.Children, func(i, j int) bool { return cp.Children[i].Name < cp.Children[j].Name })
	}

	return cp
}

// DeleteSubdomain deletes an UNATTACHED or CREATE_FAILED subdomain; one with nested children becomes IMPLICIT.
func (b *InMemoryBackend) DeleteSubdomain(name string) (*Operation, *Subdomain, error) {
	b.mu.Lock("DeleteSubdomain")
	defer b.mu.Unlock()

	s, ok := b.subdomains.Get(name)
	if !ok || s.State == subdomainStateImplicit {
		return nil, nil, notFoundError("Subdomain", name)
	}

	if s.State != subdomainStateUnattached && s.State != subdomainStateCreateFailed {
		return nil, nil, validationError("subdomain " + name + " must be UNATTACHED or CREATE_FAILED to be deleted")
	}

	out := b.subdomainViewLocked(s)
	hasChildren := len(out.Children) > 0

	if hasChildren {
		s.State = subdomainStateImplicit
	} else {
		b.removeSubdomainLocked(s)
	}

	ops := b.newOperationsLocked(opTypeDeleteSubdomain, ResourceTypeSubdomain, []string{name})

	return &ops[0], out, nil
}

func (b *InMemoryBackend) removeSubdomainLocked(s *Subdomain) {
	if s.Tags != nil {
		s.Tags.Close()
	}

	b.subdomains.Delete(s.Name)

	parent := subdomainParent(s.Name)
	if parent == "" {
		return
	}

	p, ok := b.subdomains.Get(parent)
	if !ok || p.State != subdomainStateImplicit {
		return
	}

	for _, c := range b.subdomains.All() {
		if subdomainParent(c.Name) == parent {
			return
		}
	}

	b.removeSubdomainLocked(p)
}

// GetSubdomains returns one subdomain, or every top-level subdomain with its nested ones.
func (b *InMemoryBackend) GetSubdomains(name, token string) (page.Page[*Subdomain], error) {
	b.mu.RLock("GetSubdomains")
	defer b.mu.RUnlock()

	if name != "" {
		s, ok := b.subdomains.Get(name)
		if !ok {
			return page.Page[*Subdomain]{}, notFoundError("Subdomain", name)
		}

		return paginateGeneric([]*Subdomain{b.subdomainViewLocked(s)}, token)
	}

	out := []*Subdomain{}

	for _, s := range b.subdomains.All() {
		if SubdomainDepth(s.Name) == 1 {
			out = append(out, b.subdomainViewLocked(s))
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	return paginateGeneric(out, token)
}

func (b *InMemoryBackend) distributionByARNLocked(resourceArn string) (*Distribution, bool) {
	for _, d := range b.distributions.All() {
		if d.Arn == resourceArn {
			return d, true
		}
	}

	return nil, false
}

func (b *InMemoryBackend) subdomainUsingDistributionLocked(resourceArn string) bool {
	for _, s := range b.subdomains.All() {
		for _, r := range []*SubdomainResource{s.Attached, s.Attaching} {
			if r != nil && r.Arn == resourceArn {
				return true
			}
		}
	}

	return false
}

func (b *InMemoryBackend) subdomainTargetLocked(targetArn string) (*SubdomainResource, error) {
	if targetArn == "" {
		return nil, validationError("targetResourceArn is required for ASSOCIATE and TRANSFER")
	}

	d, ok := b.distributionByARNLocked(targetArn)
	if !ok {
		return nil, notFoundError("Distribution", targetArn)
	}

	if d.CertificateName != "" {
		return nil, validationError("distribution " + d.Name + " uses a custom domain and cannot take a subdomain")
	}

	if b.subdomainUsingDistributionLocked(targetArn) {
		return nil, validationError("distribution " + d.Name + " is already associated with a subdomain")
	}

	return &SubdomainResource{Arn: d.Arn, Name: d.Name}, nil
}

// UpdateSubdomainAssociation attaches a subdomain to a distribution, detaches it, or moves it.
func (b *InMemoryBackend) UpdateSubdomainAssociation(
	action, name, targetArn string,
) (*Operation, *Subdomain, error) {
	b.mu.Lock("UpdateSubdomainAssociation")
	defer b.mu.Unlock()

	s, ok := b.subdomains.Get(name)
	if !ok || s.State == subdomainStateImplicit {
		return nil, nil, notFoundError("Subdomain", name)
	}

	from, to, err := b.applySubdomainActionLocked(s, action, targetArn)
	if err != nil {
		return nil, nil, err
	}

	b.scheduleSubdomainStateLocked(name, from, to)

	ops := b.newOperationsLocked(opTypeUpdateSubdomainAssociation, ResourceTypeSubdomain, []string{name})

	return &ops[0], b.subdomainViewLocked(s), nil
}

func (b *InMemoryBackend) applySubdomainActionLocked(s *Subdomain, action, targetArn string) (string, string, error) {
	switch action {
	case subdomainActionAssociate:
		if s.State != subdomainStateUnattached {
			return "", "", validationError("subdomain " + s.Name + " must be UNATTACHED to be associated")
		}

		target, err := b.subdomainTargetLocked(targetArn)
		if err != nil {
			return "", "", err
		}

		s.State, s.Attaching = subdomainStateAttaching, target

		return subdomainStateAttaching, subdomainStateAttached, nil
	case subdomainActionDisassociate:
		if s.State != subdomainStateAttached {
			return "", "", validationError("subdomain " + s.Name + " must be ATTACHED to be disassociated")
		}

		s.State = subdomainStateDetaching

		return subdomainStateDetaching, subdomainStateUnattached, nil
	case subdomainActionTransfer:
		if s.State != subdomainStateAttached {
			return "", "", validationError("subdomain " + s.Name + " must be ATTACHED to be transferred")
		}

		if !s.LastTransferAt.IsZero() && nowUTC().Sub(s.LastTransferAt) < subdomainTransferWindow {
			return "", "", validationError("subdomain " + s.Name + " can be transferred once every 24 hours")
		}

		target, err := b.subdomainTargetLocked(targetArn)
		if err != nil {
			return "", "", err
		}

		s.State, s.Attaching, s.LastTransferAt = subdomainStateTransferring, target, nowUTC()

		return subdomainStateTransferring, subdomainStateAttached, nil
	}

	return "", "", validationError("action must be ASSOCIATE, DISASSOCIATE or TRANSFER")
}

// distributionSubdomainLocked reports the subdomain tied to a distribution in the
// LightsailDistributionSubdomain state vocabulary.
func (b *InMemoryBackend) distributionSubdomainLocked(resourceArn string) (string, string) {
	for _, s := range b.subdomains.All() {
		switch {
		case s.Attached != nil && s.Attached.Arn == resourceArn:
			return s.Name, "Attached"
		case s.Attaching != nil && s.Attaching.Arn == resourceArn:
			return s.Name, "Attaching"
		}
	}

	return "", ""
}
