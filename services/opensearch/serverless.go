package opensearch

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/google/uuid"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
	"github.com/blackbirdworks/gopherstack/pkgs/idempotency"
)

const defaultSamlSessionTimeoutB64 = "MTY4MDAwMDAwMDAwMA=="

// Serverless collection status values.
const (
	slCollectionStatusActive   = "ACTIVE"
	slCollectionStatusCreating = "CREATING"
	slPolicyTypeData           = "data"
	slPolicyTypeNetwork        = "network"
	slSecurityConfigTypeSAML   = "saml"
)

// ServerlessCollection represents an OpenSearch Serverless collection.
type ServerlessCollection struct {
	Tags                map[string]string `json:"tags,omitempty"`
	VectorOptions       *VectorOptions    `json:"vectorOptions,omitempty"`
	StatusUntil         time.Time         `json:"statusUntil,omitzero"`
	KmsKeyArn           string            `json:"kmsKeyArn,omitempty"`
	DashboardEndpoint   string            `json:"dashboardEndpoint,omitempty"`
	Description         string            `json:"description,omitempty"`
	ID                  string            `json:"id"`
	CollectionEndpoint  string            `json:"collectionEndpoint,omitempty"`
	Name                string            `json:"name"`
	Status              string            `json:"status"`
	Type                string            `json:"type"`
	Arn                 string            `json:"arn"`
	CollectionGroupName string            `json:"collectionGroupName,omitempty"`
	DeletionProtection  string            `json:"deletionProtection,omitempty"`
	StandbyReplicas     string            `json:"standbyReplicas,omitempty"`
	CreatedDate         float64           `json:"createdDate"`
	LastModifiedDate    float64           `json:"lastModifiedDate"`
}

// VectorOptions mirrors types.VectorOptions; the SDK wire key is capitalised (serializers.go:3259).
type VectorOptions struct {
	ServerlessVectorAcceleration string `json:"ServerlessVectorAcceleration"`
}

// CollectionSettings carries the optional CreateCollection/UpdateCollection members.
type CollectionSettings struct {
	VectorOptions      *VectorOptions
	DeletionProtection string
	StandbyReplicas    string
	ClientToken        string
}

const (
	slProtectionEnabled  = "ENABLED"
	slProtectionDisabled = "DISABLED"
)

func validateCollectionSettings(st CollectionSettings, create bool) error {
	for _, f := range []struct{ name, val string }{
		{"deletionProtection", st.DeletionProtection},
		{"standbyReplicas", st.StandbyReplicas},
	} {
		if f.val == "" || f.val == slProtectionEnabled || f.val == slProtectionDisabled {
			continue
		}

		return fmt.Errorf("%w: %s must be ENABLED or DISABLED", ErrInvalidParameter, f.name)
	}

	if !create && st.StandbyReplicas != "" {
		return fmt.Errorf("%w: standbyReplicas cannot be updated", ErrInvalidParameter)
	}

	if v := st.VectorOptions; v != nil {
		switch v.ServerlessVectorAcceleration {
		case "ENABLED", "DISABLED", "ALLOWED":
		default:
			return fmt.Errorf(
				"%w: vectorOptions.serverlessVectorAcceleration must be ENABLED, DISABLED or ALLOWED",
				ErrInvalidParameter,
			)
		}
	}

	return nil
}

// wireServerlessCollection is ServerlessCollection's wire twin for every AOSS
// response that marshals a collection directly: CreateCollection,
// DeleteCollection, and BatchGetCollection's detail and summary forms, on
// both the fabricated REST path (handler_serverless.go) and the real
// JSON-RPC path (handler_serverless_jsonrpc.go). Real CollectionDetail,
// CollectionSummary, CreateCollectionDetail and DeleteCollectionDetail
// (opensearchserverless v1.34.4 types.go:115-173,349-390,480-495) have
// neither tags nor statusUntil. StatusUntil is the emulator's internal
// lifecycle deadline and MUST stay persisted on ServerlessCollection (do not
// retag it json:"-"); the nil *struct{} fields here shadow the embedded ones
// and, with omitempty, drop both keys from the wire.
type wireServerlessCollection struct {
	*ServerlessCollection
	Tags        *struct{} `json:"tags,omitempty"`
	StatusUntil *struct{} `json:"statusUntil,omitempty"`
}

func toWireServerlessCollection(coll *ServerlessCollection) *wireServerlessCollection {
	if coll == nil {
		return nil
	}

	return &wireServerlessCollection{ServerlessCollection: coll}
}

func toWireServerlessCollections(colls []*ServerlessCollection) []*wireServerlessCollection {
	out := make([]*wireServerlessCollection, len(colls))
	for i, c := range colls {
		out[i] = toWireServerlessCollection(c)
	}

	return out
}

// ServerlessAccessPolicy represents an OpenSearch Serverless access policy.
type ServerlessAccessPolicy struct {
	Description      string  `json:"description,omitempty"`
	Name             string  `json:"name"`
	Policy           string  `json:"policy"`
	PolicyVersion    string  `json:"policyVersion"`
	Type             string  `json:"type"`
	CreatedDate      float64 `json:"createdDate"`
	LastModifiedDate float64 `json:"lastModifiedDate"`
}

// ServerlessSecurityConfig represents an OpenSearch Serverless security config.
type ServerlessSecurityConfig struct {
	SamlOptions      *ServerlessSAMLOptions `json:"samlOptions,omitempty"`
	ConfigVersion    string                 `json:"configVersion"`
	Description      string                 `json:"description,omitempty"`
	ID               string                 `json:"id"`
	Type             string                 `json:"type"`
	CreatedDate      float64                `json:"createdDate"`
	LastModifiedDate float64                `json:"lastModifiedDate"`
}

// ServerlessSAMLOptions holds SAML options for a serverless security config.
type ServerlessSAMLOptions struct {
	GroupAttribute string `json:"groupAttribute,omitempty"`
	Metadata       string `json:"metadata,omitempty"`
	UserAttribute  string `json:"userAttribute,omitempty"`
	SessionTimeout int    `json:"sessionTimeout,omitempty"`
}

// ServerlessEncryptionPolicy represents an OpenSearch Serverless encryption policy.
type ServerlessEncryptionPolicy struct {
	Description      string  `json:"description,omitempty"`
	Name             string  `json:"name"`
	Policy           string  `json:"policy"`
	PolicyVersion    string  `json:"policyVersion"`
	Type             string  `json:"type"`
	CreatedDate      float64 `json:"createdDate"`
	LastModifiedDate float64 `json:"lastModifiedDate"`
}

// ServerlessNetworkPolicy represents an OpenSearch Serverless network policy.
type ServerlessNetworkPolicy struct {
	Description      string  `json:"description,omitempty"`
	Name             string  `json:"name"`
	Policy           string  `json:"policy"`
	PolicyVersion    string  `json:"policyVersion"`
	Type             string  `json:"type"`
	CreatedDate      float64 `json:"createdDate"`
	LastModifiedDate float64 `json:"lastModifiedDate"`
}

// serverlessCollectionKey returns a stable key for a collection by name.
func serverlessCollectionKey(name string) string { return "sl-coll:" + name }

// serverlessAccessPolicyKey returns a key for an access policy by type and name.
func serverlessAccessPolicyKey(policyType, name string) string {
	return "sl-ap:" + policyType + ":" + name
}

// serverlessSecurityConfigKey returns a key for a security config by ID.
func serverlessSecurityConfigKey(id string) string { return "sl-sc:" + id }

// serverlessEncryptionPolicyKey returns a key for an encryption policy.
func serverlessEncryptionPolicyKey(policyType, name string) string {
	return "sl-ep:" + policyType + ":" + name
}

// serverlessNetworkPolicyKey returns a key for a network policy.
func serverlessNetworkPolicyKey(policyType, name string) string {
	return "sl-np:" + policyType + ":" + name
}

// CreateServerlessCollection creates a new OpenSearch Serverless collection.
// collectionGroupName is CreateCollectionInput's own field (api_op_CreateCollection.go)
// -- UpdateCollectionInput has no such member in the pinned SDK, so group
// membership is assigned once, here, and is immutable via UpdateCollection
// (see UpdateServerlessCollection).
func (b *InMemoryBackend) CreateServerlessCollection(
	name, collectionType, description, kmsKeyArn, collectionGroupName string,
	tagMap map[string]string, st CollectionSettings,
) (*ServerlessCollection, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: Name is required", ErrInvalidParameter)
	}

	if err := validateCollectionSettings(st, true); err != nil {
		return nil, err
	}

	fp := idempotency.Fingerprint(struct {
		Tags                                                    map[string]string
		Settings                                                CollectionSettings
		Name, Type, Description, KmsKeyArn, CollectionGroupName string
	}{tagMap, CollectionSettings{
		VectorOptions: st.VectorOptions, DeletionProtection: st.DeletionProtection, StandbyReplicas: st.StandbyReplicas,
	}, name, collectionType, description, kmsKeyArn, collectionGroupName})

	coll, err := idempotency.Create(
		b.collIdem, "CreateCollection", st.ClientToken, fp,
		func(c *ServerlessCollection) string { return c.ID },
		b.getServerlessCollectionByID,
		func() (*ServerlessCollection, error) {
			return b.createServerlessCollection(
				name,
				collectionType,
				description,
				kmsKeyArn,
				collectionGroupName,
				tagMap,
				st,
			)
		},
	)
	if errors.Is(err, idempotency.ErrParamsMismatch) {
		return nil, fmt.Errorf("%w: clientToken already used with different parameters", ErrApplicationAlreadyExists)
	}

	return coll, err
}

func (b *InMemoryBackend) getServerlessCollectionByID(id string) (*ServerlessCollection, error) {
	if got := b.BatchGetServerlessCollections([]string{id}, nil); len(got) > 0 {
		return got[0], nil
	}

	return nil, ErrApplicationNotFound
}

func (b *InMemoryBackend) createServerlessCollection(
	name, collectionType, description, kmsKeyArn, collectionGroupName string,
	tagMap map[string]string, st CollectionSettings,
) (*ServerlessCollection, error) {
	b.mu.Lock("CreateServerlessCollection")
	defer b.mu.Unlock()

	if collectionGroupName != "" {
		if _, ok := b.serverlessCollectionGroupByNameLocked(collectionGroupName); !ok {
			// CreateCollection's declared exceptions (deserializers.go
			// awsAwsjson10_deserializeOpErrorCreateCollection) are
			// ConflictException/InternalServerException/OcuLimitExceededException/
			// ServiceQuotaExceededException/ValidationException -- no
			// ResourceNotFoundException -- so an unresolvable group name surfaces
			// as ValidationException.
			return nil, fmt.Errorf(
				"%w: collection group %s not found", ErrInvalidParameter, collectionGroupName,
			)
		}
	}

	if existing, ok := b.slCollections.Get(serverlessCollectionKey(name)); ok &&
		!collectionDeleteElapsed(existing, b.clock()) {
		return nil, fmt.Errorf("%w: collection %s already exists", ErrApplicationAlreadyExists, name)
	}

	b.slCollCounter++
	id := fmt.Sprintf("sl-%d", b.slCollCounter)

	now := float64(time.Now().Unix())
	region := b.region
	accountID := b.accountID
	collARN := arn.Build("aoss", region, accountID, fmt.Sprintf("collection/%s", id))
	collEndpoint := fmt.Sprintf("https://%s.%s.aoss.amazonaws.com", id, region)
	dashEndpoint := fmt.Sprintf("https://%s.%s.aoss.amazonaws.com/_dashboards", id, region)

	if collectionType == "" {
		collectionType = "SEARCH"
	}

	coll := &ServerlessCollection{
		ID:                  id,
		Name:                name,
		Arn:                 collARN,
		Status:              slCollectionStatusActive,
		Type:                collectionType,
		Description:         description,
		KmsKeyArn:           kmsKeyArn,
		CollectionGroupName: collectionGroupName,
		DeletionProtection:  st.DeletionProtection,
		StandbyReplicas:     st.StandbyReplicas,
		VectorOptions:       st.VectorOptions,
		CollectionEndpoint:  collEndpoint,
		DashboardEndpoint:   dashEndpoint,
		CreatedDate:         now,
		LastModifiedDate:    now,
		Tags:                tagMap,
	}

	// Real CREATING → ACTIVE transition. With no configured delay this settles
	// immediately (preserving the historical fast behaviour); with a delay the
	// collection is observably CREATING until the window elapses.
	if b.processingDelay > 0 {
		coll.Status = slCollectionStatusCreating
		coll.StatusUntil = b.clock().Add(b.processingDelay)
	}

	b.slCollections.Put(coll)

	cp := *coll
	cp.Tags = maps.Clone(coll.Tags)
	resolveCollectionStatus(&cp, b.clock())

	return &cp, nil
}

// resolveCollectionStatus settles a collection copy's transient CREATING status
// to ACTIVE once its window has elapsed. It never mutates stored state.
func resolveCollectionStatus(c *ServerlessCollection, now time.Time) {
	if c.Status == slCollectionStatusCreating && !c.StatusUntil.IsZero() &&
		!now.Before(c.StatusUntil) {
		c.Status = slCollectionStatusActive
	}
}

// collectionDeleteElapsed reports whether a DELETING collection has passed its
// window and should be treated as removed.
func collectionDeleteElapsed(c *ServerlessCollection, now time.Time) bool {
	return c.Status == statusDeleting && !c.StatusUntil.IsZero() && !now.Before(c.StatusUntil)
}

// purgeExpiredCollectionsLocked removes collections past their deleting window.
// The caller must hold the write lock.
func (b *InMemoryBackend) purgeExpiredCollectionsLocked() {
	now := b.clock()
	for _, c := range b.slCollections.All() {
		if collectionDeleteElapsed(c, now) {
			b.slCollections.Delete(serverlessCollectionKey(c.Name))
			b.removeIngestionLocked(ingestScopeCollection, c.ID)
		}
	}
}

// BatchGetServerlessCollections returns a list of collections by IDs or names.
// Empty ids/names returns all collections.
func (b *InMemoryBackend) BatchGetServerlessCollections(ids, names []string) []*ServerlessCollection {
	b.mu.RLock("BatchGetServerlessCollections")
	defer b.mu.RUnlock()

	idSet := make(map[string]bool, len(ids))
	nameSet := make(map[string]bool, len(names))
	for _, id := range ids {
		idSet[id] = true
	}
	for _, n := range names {
		nameSet[n] = true
	}

	now := b.clock()

	var out []*ServerlessCollection

	for _, c := range b.slCollections.All() {
		if collectionDeleteElapsed(c, now) {
			continue
		}

		if len(idSet) == 0 && len(nameSet) == 0 {
			cp := *c
			cp.Tags = maps.Clone(c.Tags)
			resolveCollectionStatus(&cp, now)
			out = append(out, &cp)

			continue
		}

		if idSet[c.ID] || nameSet[c.Name] {
			cp := *c
			cp.Tags = maps.Clone(c.Tags)
			resolveCollectionStatus(&cp, now)
			out = append(out, &cp)
		}
	}

	return out
}

// DeleteServerlessCollection removes a collection by ID. With a processing delay
// configured the collection first enters an observable DELETING window before it
// is finally removed.
func (b *InMemoryBackend) DeleteServerlessCollection(id string) (*ServerlessCollection, error) {
	b.mu.Lock("DeleteServerlessCollection")
	defer b.mu.Unlock()

	b.purgeExpiredCollectionsLocked()

	now := b.clock()

	for _, c := range b.slCollections.All() {
		if c.ID != id || collectionDeleteElapsed(c, now) {
			continue
		}

		if c.DeletionProtection == slProtectionEnabled {
			return nil, fmt.Errorf(
				"%w: collection %s has deletion protection enabled",
				ErrServerlessDeletionProtected,
				id,
			)
		}

		if b.processingDelay == 0 {
			cp := *c
			cp.Tags = maps.Clone(c.Tags)
			cp.Status = statusDeleted
			b.slCollections.Delete(serverlessCollectionKey(c.Name))
			b.removeIngestionLocked(ingestScopeCollection, c.ID)

			return &cp, nil
		}

		c.Status = statusDeleting
		c.StatusUntil = now.Add(b.processingDelay)
		cp := *c
		cp.Tags = maps.Clone(c.Tags)

		return &cp, nil
	}

	return nil, fmt.Errorf("%w: serverless collection %s not found", ErrDomainNotFound, id)
}

// serverlessCollectionByIDLocked finds a collection by ID (collections are
// keyed by name in slCollections, so this is a scan). Caller must hold at
// least a read lock.
func (b *InMemoryBackend) serverlessCollectionByIDLocked(id string) (*ServerlessCollection, bool) {
	for _, c := range b.slCollections.All() {
		if c.ID == id {
			return c, true
		}
	}

	return nil, false
}

// UpdateServerlessCollection applies description, deletion protection and vector options.
func (b *InMemoryBackend) UpdateServerlessCollection(
	id, description string, st CollectionSettings,
) (*ServerlessCollection, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: Id is required", ErrInvalidParameter)
	}

	if err := validateCollectionSettings(st, false); err != nil {
		return nil, err
	}

	b.mu.Lock("UpdateServerlessCollection")
	defer b.mu.Unlock()

	b.purgeExpiredCollectionsLocked()

	c, ok := b.serverlessCollectionByIDLocked(id)
	if !ok {
		// UpdateCollection's declared exceptions (deserializers.go
		// awsAwsjson10_deserializeOpErrorUpdateCollection) are ConflictException/
		// InternalServerException/ValidationException only -- no
		// ResourceNotFoundException -- so an unknown Id surfaces as
		// ValidationException, not a 404.
		return nil, fmt.Errorf("%w: collection %s not found", ErrInvalidParameter, id)
	}

	if description != "" {
		c.Description = description
	}

	if st.DeletionProtection != "" {
		c.DeletionProtection = st.DeletionProtection
	}

	if st.VectorOptions != nil {
		c.VectorOptions = st.VectorOptions
	}

	c.LastModifiedDate = float64(time.Now().Unix())

	cp := *c
	cp.Tags = maps.Clone(c.Tags)
	resolveCollectionStatus(&cp, b.clock())

	return &cp, nil
}

// CreateServerlessAccessPolicy creates a new access policy.
func (b *InMemoryBackend) CreateServerlessAccessPolicy(
	policyType, name, description, policy string,
) (*ServerlessAccessPolicy, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: Name is required", ErrInvalidParameter)
	}

	b.mu.Lock("CreateServerlessAccessPolicy")
	defer b.mu.Unlock()

	key := serverlessAccessPolicyKey(policyType, name)
	if b.slAccessPolicies.Has(key) {
		return nil, fmt.Errorf("%w: access policy %s already exists", ErrApplicationAlreadyExists, name)
	}

	now := float64(time.Now().Unix())
	ap := &ServerlessAccessPolicy{
		Name:             name,
		Type:             policyType,
		Policy:           policy,
		Description:      description,
		PolicyVersion:    defaultSamlSessionTimeoutB64,
		CreatedDate:      now,
		LastModifiedDate: now,
	}

	b.slAccessPolicies.Put(ap)

	cp := *ap

	return &cp, nil
}

// GetServerlessAccessPolicy retrieves an access policy by type and name.
func (b *InMemoryBackend) GetServerlessAccessPolicy(policyType, name string) (*ServerlessAccessPolicy, error) {
	b.mu.RLock("GetServerlessAccessPolicy")
	defer b.mu.RUnlock()

	ap, ok := b.slAccessPolicies.Get(serverlessAccessPolicyKey(policyType, name))
	if !ok {
		return nil, fmt.Errorf("%w: access policy %s not found", ErrApplicationNotFound, name)
	}

	cp := *ap

	return &cp, nil
}

// ListServerlessAccessPolicies lists access policies filtered by type.
func (b *InMemoryBackend) ListServerlessAccessPolicies(policyType string) []*ServerlessAccessPolicy {
	b.mu.RLock("ListServerlessAccessPolicies")
	defer b.mu.RUnlock()

	var out []*ServerlessAccessPolicy

	for _, ap := range b.slAccessPolicies.All() {
		if policyType == "" || ap.Type == policyType {
			cp := *ap
			out = append(out, &cp)
		}
	}

	return out
}

// UpdateServerlessAccessPolicy updates an existing access policy.
func (b *InMemoryBackend) UpdateServerlessAccessPolicy(
	policyType, name, description, policy, policyVersion string,
) (*ServerlessAccessPolicy, error) {
	b.mu.Lock("UpdateServerlessAccessPolicy")
	defer b.mu.Unlock()

	ap, ok := b.slAccessPolicies.Get(serverlessAccessPolicyKey(policyType, name))
	if !ok {
		return nil, fmt.Errorf("%w: access policy %s not found", ErrApplicationNotFound, name)
	}

	if description != "" {
		ap.Description = description
	}

	if policy != "" {
		ap.Policy = policy
	}

	_ = policyVersion
	ap.LastModifiedDate = float64(time.Now().Unix())
	// uuid suffix: UnixMilli alone collides across same-instant updates under synctest.
	ap.PolicyVersion = newServerlessVersion()

	cp := *ap

	return &cp, nil
}

// DeleteServerlessAccessPolicy removes an access policy by type and name.
func (b *InMemoryBackend) DeleteServerlessAccessPolicy(policyType, name string) error {
	b.mu.Lock("DeleteServerlessAccessPolicy")
	defer b.mu.Unlock()

	key := serverlessAccessPolicyKey(policyType, name)
	if !b.slAccessPolicies.Has(key) {
		return fmt.Errorf("%w: access policy %s not found", ErrApplicationNotFound, name)
	}

	b.slAccessPolicies.Delete(key)

	return nil
}

// CreateServerlessSecurityConfig creates a new security config.
func (b *InMemoryBackend) CreateServerlessSecurityConfig(
	configType, description string,
	samlOptions *ServerlessSAMLOptions,
) (*ServerlessSecurityConfig, error) {
	b.mu.Lock("CreateServerlessSecurityConfig")
	defer b.mu.Unlock()

	b.slSecConfigCounter++
	id := fmt.Sprintf("saml/%s/%d", b.accountID, b.slSecConfigCounter)

	now := float64(time.Now().Unix())
	sc := &ServerlessSecurityConfig{
		ID:               id,
		Type:             configType,
		Description:      description,
		SamlOptions:      samlOptions,
		ConfigVersion:    defaultSamlSessionTimeoutB64,
		CreatedDate:      now,
		LastModifiedDate: now,
	}

	b.slSecurityConfigs.Put(sc)

	cp := *sc

	return &cp, nil
}

// GetServerlessSecurityConfig retrieves a security config by ID.
func (b *InMemoryBackend) GetServerlessSecurityConfig(id string) (*ServerlessSecurityConfig, error) {
	b.mu.RLock("GetServerlessSecurityConfig")
	defer b.mu.RUnlock()

	sc, ok := b.slSecurityConfigs.Get(serverlessSecurityConfigKey(id))
	if !ok {
		return nil, fmt.Errorf("%w: security config %s not found", ErrApplicationNotFound, id)
	}

	cp := *sc

	return &cp, nil
}

// ListServerlessSecurityConfigs lists security configs filtered by type.
func (b *InMemoryBackend) ListServerlessSecurityConfigs(configType string) []*ServerlessSecurityConfig {
	b.mu.RLock("ListServerlessSecurityConfigs")
	defer b.mu.RUnlock()

	var out []*ServerlessSecurityConfig

	for _, sc := range b.slSecurityConfigs.All() {
		if configType == "" || sc.Type == configType {
			cp := *sc
			out = append(out, &cp)
		}
	}

	return out
}

// UpdateServerlessSecurityConfig updates an existing security config.
func (b *InMemoryBackend) UpdateServerlessSecurityConfig(
	id, description, configVersion string,
	samlOptions *ServerlessSAMLOptions,
) (*ServerlessSecurityConfig, error) {
	b.mu.Lock("UpdateServerlessSecurityConfig")
	defer b.mu.Unlock()

	sc, ok := b.slSecurityConfigs.Get(serverlessSecurityConfigKey(id))
	if !ok {
		return nil, fmt.Errorf("%w: security config %s not found", ErrApplicationNotFound, id)
	}

	if description != "" {
		sc.Description = description
	}

	if samlOptions != nil {
		sc.SamlOptions = samlOptions
	}

	_ = configVersion
	sc.LastModifiedDate = float64(time.Now().Unix())
	// uuid suffix: UnixMilli alone collides across same-instant updates under synctest.
	sc.ConfigVersion = newServerlessVersion()

	cp := *sc

	return &cp, nil
}

// DeleteServerlessSecurityConfig removes a security config by ID.
func (b *InMemoryBackend) DeleteServerlessSecurityConfig(id string) error {
	b.mu.Lock("DeleteServerlessSecurityConfig")
	defer b.mu.Unlock()

	key := serverlessSecurityConfigKey(id)
	if !b.slSecurityConfigs.Has(key) {
		return fmt.Errorf("%w: security config %s not found", ErrApplicationNotFound, id)
	}

	b.slSecurityConfigs.Delete(key)

	return nil
}

// CreateServerlessEncryptionPolicy creates a new encryption policy.
func (b *InMemoryBackend) CreateServerlessEncryptionPolicy(
	policyType, name, description, policy string,
) (*ServerlessEncryptionPolicy, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: Name is required", ErrInvalidParameter)
	}

	b.mu.Lock("CreateServerlessEncryptionPolicy")
	defer b.mu.Unlock()

	key := serverlessEncryptionPolicyKey(policyType, name)
	if b.slEncryptionPolicies.Has(key) {
		return nil, fmt.Errorf("%w: encryption policy %s already exists", ErrApplicationAlreadyExists, name)
	}

	now := float64(time.Now().Unix())
	ep := &ServerlessEncryptionPolicy{
		Name:             name,
		Type:             policyType,
		Policy:           policy,
		Description:      description,
		PolicyVersion:    defaultSamlSessionTimeoutB64,
		CreatedDate:      now,
		LastModifiedDate: now,
	}

	b.slEncryptionPolicies.Put(ep)

	cp := *ep

	return &cp, nil
}

// GetServerlessEncryptionPolicy retrieves an encryption policy by type and name.
func (b *InMemoryBackend) GetServerlessEncryptionPolicy(policyType, name string) (*ServerlessEncryptionPolicy, error) {
	b.mu.RLock("GetServerlessEncryptionPolicy")
	defer b.mu.RUnlock()

	ep, ok := b.slEncryptionPolicies.Get(serverlessEncryptionPolicyKey(policyType, name))
	if !ok {
		return nil, fmt.Errorf("%w: encryption policy %s not found", ErrApplicationNotFound, name)
	}

	cp := *ep

	return &cp, nil
}

// ListServerlessEncryptionPolicies lists encryption policies filtered by type.
func (b *InMemoryBackend) ListServerlessEncryptionPolicies(policyType string) []*ServerlessEncryptionPolicy {
	b.mu.RLock("ListServerlessEncryptionPolicies")
	defer b.mu.RUnlock()

	var out []*ServerlessEncryptionPolicy

	for _, ep := range b.slEncryptionPolicies.All() {
		if policyType == "" || ep.Type == policyType {
			cp := *ep
			out = append(out, &cp)
		}
	}

	return out
}

// UpdateServerlessEncryptionPolicy updates an existing encryption policy.
func (b *InMemoryBackend) UpdateServerlessEncryptionPolicy(
	policyType, name, description, policy, policyVersion string,
) (*ServerlessEncryptionPolicy, error) {
	b.mu.Lock("UpdateServerlessEncryptionPolicy")
	defer b.mu.Unlock()

	ep, ok := b.slEncryptionPolicies.Get(serverlessEncryptionPolicyKey(policyType, name))
	if !ok {
		return nil, fmt.Errorf("%w: encryption policy %s not found", ErrApplicationNotFound, name)
	}

	if description != "" {
		ep.Description = description
	}

	if policy != "" {
		ep.Policy = policy
	}

	_ = policyVersion
	ep.LastModifiedDate = float64(time.Now().Unix())
	// uuid suffix: UnixMilli alone collides across same-instant updates under synctest.
	ep.PolicyVersion = newServerlessVersion()

	cp := *ep

	return &cp, nil
}

// DeleteServerlessEncryptionPolicy removes an encryption policy.
func (b *InMemoryBackend) DeleteServerlessEncryptionPolicy(policyType, name string) error {
	b.mu.Lock("DeleteServerlessEncryptionPolicy")
	defer b.mu.Unlock()

	key := serverlessEncryptionPolicyKey(policyType, name)
	if !b.slEncryptionPolicies.Has(key) {
		return fmt.Errorf("%w: encryption policy %s not found", ErrApplicationNotFound, name)
	}

	b.slEncryptionPolicies.Delete(key)

	return nil
}

// CreateServerlessNetworkPolicy creates a new network policy.
func (b *InMemoryBackend) CreateServerlessNetworkPolicy(
	policyType, name, description, policy string,
) (*ServerlessNetworkPolicy, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: Name is required", ErrInvalidParameter)
	}

	b.mu.Lock("CreateServerlessNetworkPolicy")
	defer b.mu.Unlock()

	key := serverlessNetworkPolicyKey(policyType, name)
	if b.slNetworkPolicies.Has(key) {
		return nil, fmt.Errorf("%w: network policy %s already exists", ErrApplicationAlreadyExists, name)
	}

	now := float64(time.Now().Unix())
	np := &ServerlessNetworkPolicy{
		Name:             name,
		Type:             policyType,
		Policy:           policy,
		Description:      description,
		PolicyVersion:    defaultSamlSessionTimeoutB64,
		CreatedDate:      now,
		LastModifiedDate: now,
	}

	b.slNetworkPolicies.Put(np)

	cp := *np

	return &cp, nil
}

// ListServerlessNetworkPolicies lists network policies filtered by type.
func (b *InMemoryBackend) ListServerlessNetworkPolicies(policyType string) []*ServerlessNetworkPolicy {
	b.mu.RLock("ListServerlessNetworkPolicies")
	defer b.mu.RUnlock()

	var out []*ServerlessNetworkPolicy

	for _, np := range b.slNetworkPolicies.All() {
		if policyType == "" || np.Type == policyType {
			cp := *np
			out = append(out, &cp)
		}
	}

	return out
}

// DeleteServerlessNetworkPolicy removes a network policy.
func (b *InMemoryBackend) DeleteServerlessNetworkPolicy(policyType, name string) error {
	b.mu.Lock("DeleteServerlessNetworkPolicy")
	defer b.mu.Unlock()

	key := serverlessNetworkPolicyKey(policyType, name)
	if !b.slNetworkPolicies.Has(key) {
		return fmt.Errorf("%w: network policy %s not found", ErrApplicationNotFound, name)
	}

	b.slNetworkPolicies.Delete(key)

	return nil
}

// maxServerlessTagsPerResource is AOSS's documented per-resource tag cap
// (TagResource doc: "You can associate up to 50 tags with an OpenSearch
// Serverless resource").
const maxServerlessTagsPerResource = 50

// findServerlessCollectionByARNLocked returns the collection whose ARN
// matches resourceArn, or nil. Collections have no ARN index, only the
// name-keyed slCollections table, so this scans -- same approach as
// resolveDataSourceRefLocked in data_source_attachments.go. Caller must
// hold at least a read lock.
func (b *InMemoryBackend) findServerlessCollectionByARNLocked(resourceArn string) *ServerlessCollection {
	for _, c := range b.slCollections.All() {
		if c.Arn == resourceArn {
			return c
		}
	}

	return nil
}

// ListServerlessResourceTags returns the tags on the collection identified
// by resourceArn. Only collections are taggable here: the real
// ListTagsForResource/TagResource/UntagResource also cover collection
// groups, VPC endpoints and lifecycle policies, none of which this package
// models (see sdk_completeness_test.go's notImplemented list).
func (b *InMemoryBackend) ListServerlessResourceTags(resourceArn string) (map[string]string, error) {
	b.mu.RLock("ListServerlessResourceTags")
	defer b.mu.RUnlock()

	c := b.findServerlessCollectionByARNLocked(resourceArn)
	if c == nil {
		return nil, fmt.Errorf("%w: resource not found for ARN %s", ErrDomainNotFound, resourceArn)
	}

	out := make(map[string]string, len(c.Tags))
	maps.Copy(out, c.Tags)

	return out, nil
}

// TagServerlessResource adds or overwrites tags on the collection identified
// by resourceArn.
func (b *InMemoryBackend) TagServerlessResource(resourceArn string, tagMap map[string]string) error {
	b.mu.Lock("TagServerlessResource")
	defer b.mu.Unlock()

	c := b.findServerlessCollectionByARNLocked(resourceArn)
	if c == nil {
		return fmt.Errorf("%w: resource not found for ARN %s", ErrDomainNotFound, resourceArn)
	}

	newKeys := 0
	for k := range tagMap {
		if _, ok := c.Tags[k]; !ok {
			newKeys++
		}
	}

	if total := len(c.Tags) + newKeys; total > maxServerlessTagsPerResource {
		return fmt.Errorf(
			"%w: %d tag(s) would exceed the %d-tag limit",
			ErrServerlessTagLimitExceeded, total, maxServerlessTagsPerResource,
		)
	}

	if c.Tags == nil {
		c.Tags = make(map[string]string, len(tagMap))
	}

	maps.Copy(c.Tags, tagMap)

	return nil
}

// UntagServerlessResource removes the given tag keys from the collection
// identified by resourceArn.
func (b *InMemoryBackend) UntagServerlessResource(resourceArn string, tagKeys []string) error {
	b.mu.Lock("UntagServerlessResource")
	defer b.mu.Unlock()

	c := b.findServerlessCollectionByARNLocked(resourceArn)
	if c == nil {
		return fmt.Errorf("%w: resource not found for ARN %s", ErrDomainNotFound, resourceArn)
	}

	for _, k := range tagKeys {
		delete(c.Tags, k)
	}

	return nil
}

// newServerlessVersion returns an unpadded base64 "<millis>_<n>" token, the shape AOSS policy and config versions take.
func newServerlessVersion() string {
	const span = 1_000_000

	u := uuid.New()
	raw := fmt.Sprintf("%d_%06d", time.Now().UnixMilli(), binary.BigEndian.Uint32(u[:4])%span)

	return base64.RawStdEncoding.EncodeToString([]byte(raw))
}
