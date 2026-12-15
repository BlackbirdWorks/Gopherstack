package networkfirewall

import (
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/store"
)

type policyCreate struct {
	enc    *EncryptionConfiguration
	label  string
	op     string
	name   string
	desc   string
	tags   []Tag
	dryRun bool
}

// createPolicy runs the create flow shared by both policy generations; respond runs under the lock.
func createPolicy[R any](
	b *InMemoryBackend, c policyCreate, tbl *store.Table[R],
	validate func() error, build func(policyMeta) *R, respond func(*R),
) error {
	if err := validateCreatePolicyFields(c.label, c.name, c.desc, c.enc, c.tags); err != nil {
		return err
	}

	b.mu.Lock(c.op)
	defer b.mu.Unlock()

	if err := validate(); err != nil {
		return err
	}

	policyARN := b.arnFor(kindPolicy, c.name)
	if b.policyExistsLocked(policyARN) {
		return invalid("A firewall policy named %s already exists", c.name)
	}

	r := build(newPolicyMeta(c.name, c.desc, policyARN, c.enc, c.tags))
	if !c.dryRun {
		tbl.Put(r)
	}

	respond(r)

	return nil
}

type policyUpdate struct {
	enc    *EncryptionConfiguration
	op     string
	arn    string
	name   string
	token  string
	desc   string
	dryRun bool
}

type policyKind[R, B, O any] struct {
	find     func(arn, name string) (*R, error)
	meta     func(*R) *policyMeta
	validate func(*B) error
	apply    func(*R, *B)
	respond  func(*R) *O
}

// updatePolicy runs the token-guarded update flow shared by both policy generations.
func updatePolicy[R, B, O any](b *InMemoryBackend, u policyUpdate, body *B, k policyKind[R, B, O]) (*O, error) {
	if err := validateUpdatePolicyFields(u.desc, u.enc); err != nil {
		return nil, err
	}

	b.mu.Lock(u.op)
	defer b.mu.Unlock()

	r, err := k.find(u.arn, u.name)
	if err != nil {
		return nil, err
	}

	if err = requireToken(k.meta(r).UpdateToken, u.token); err != nil {
		return nil, err
	}

	if err = k.validate(body); err != nil {
		return nil, err
	}

	next := *r
	k.apply(&next, body)
	k.meta(&next).revise(u.desc, u.enc)

	if u.dryRun {
		return k.respond(&next), nil
	}

	*r = next

	return k.respond(r), nil
}

// deletePolicy runs the delete flow shared by both policy generations; respond runs under the lock.
func deletePolicy[R, O any](
	b *InMemoryBackend, op, arnStr, name string, tbl *store.Table[R],
	find func(arn, name string) (*R, error), meta func(*R) *policyMeta, respond func(*R) *O,
) (*O, error) {
	b.mu.Lock(op)
	defer b.mu.Unlock()

	b.sweepLocked(time.Now())

	r, err := find(arnStr, name)
	if err != nil {
		return nil, err
	}

	m := meta(r)

	for _, fw := range b.firewalls.All() {
		if fw.PolicyARN == m.ARN {
			return nil, invalidOp("The firewall policy %s is in use by firewall %s", m.Name, fw.Name)
		}
	}

	out := respond(r)
	tbl.Delete(m.ARN)
	b.resourcePolicies.Delete(m.ARN)

	return out, nil
}
