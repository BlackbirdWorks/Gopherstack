package quicksight

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"
)

const (
	inboundConnectorTypeQuickDesktop = "QUICK_DESKTOP"

	inboundConnectorEnabled  = "ENABLED"
	inboundConnectorDisabled = "DISABLED"
)

func inboundConnectorKey(accountID, id string) string { return accountID + "/" + id }

type storedConnectorAssociation struct {
	CreatedAt      time.Time `json:"createdAt"`
	ApplicationArn string    `json:"applicationArn"`
}

type storedInboundConnector struct {
	CreatedAt          time.Time                    `json:"createdAt"`
	UpdatedAt          time.Time                    `json:"updatedAt"`
	InboundConnectorID string                       `json:"inboundConnectorId"`
	Arn                string                       `json:"arn"`
	Name               string                       `json:"name"`
	Description        string                       `json:"description,omitempty"`
	Status             string                       `json:"status"`
	TenantURL          string                       `json:"tenantUrl"`
	ConnectorType      string                       `json:"connectorType"`
	Associations       []storedConnectorAssociation `json:"associations,omitempty"`
}

// InboundConnector is a registered inbound connector.
type InboundConnector = storedInboundConnector

func cloneConnector(c *storedInboundConnector) *InboundConnector {
	cp := *c
	cp.Associations = slices.Clone(c.Associations)

	return &cp
}

// CreateInboundConnector registers a connector.
func (b *InMemoryBackend) CreateInboundConnector(
	id, name, description, connectorType string,
	tags map[string]string,
) (*InboundConnector, error) {
	if id == "" || name == "" {
		return nil, fmt.Errorf("%w: InboundConnectorId and Name are required", ErrValidation)
	}

	if connectorType != inboundConnectorTypeQuickDesktop {
		return nil, fmt.Errorf("%w: InboundConnectorType must be %s", ErrValidation, inboundConnectorTypeQuickDesktop)
	}

	b.mu.Lock("CreateInboundConnector")
	defer b.mu.Unlock()

	key := inboundConnectorKey(b.accountID, id)
	if b.inboundConnectors.Has(key) {
		return nil, fmt.Errorf("%w: inbound connector %s already exists", ErrInboundConnectorExists, id)
	}

	now := time.Now().UTC()
	c := &storedInboundConnector{
		CreatedAt: now, UpdatedAt: now, InboundConnectorID: id,
		Arn:  b.buildARN("inbound-connector", id),
		Name: name, Description: description, Status: inboundConnectorEnabled,
		TenantURL: b.tenantURL("inbound-connector", id), ConnectorType: connectorType,
	}
	b.inboundConnectors.Put(c)

	if len(tags) > 0 {
		b.tags[c.Arn] = maps.Clone(tags)
	}

	return cloneConnector(c), nil
}

// DescribeInboundConnector returns one connector.
func (b *InMemoryBackend) DescribeInboundConnector(id string) (*InboundConnector, error) {
	b.mu.RLock("DescribeInboundConnector")
	defer b.mu.RUnlock()

	c, ok := b.inboundConnectors.Get(inboundConnectorKey(b.accountID, id))
	if !ok {
		return nil, fmt.Errorf("%w: inbound connector %s not found", ErrInboundConnectorNotFound, id)
	}

	return cloneConnector(c), nil
}

// ListInboundConnectors lists connectors, optionally filtered by type, ordered by ID.
func (b *InMemoryBackend) ListInboundConnectors(
	types []string,
	maxResults int32,
	nextToken string,
) ([]*InboundConnector, string) {
	b.mu.RLock("ListInboundConnectors")
	defer b.mu.RUnlock()

	var all []*InboundConnector

	for _, c := range b.inboundConnectors.All() {
		if len(types) == 0 || slices.Contains(types, c.ConnectorType) {
			all = append(all, cloneConnector(c))
		}
	}

	sort.Slice(all, func(i, j int) bool { return all[i].InboundConnectorID < all[j].InboundConnectorID })

	return paginateOffset(all, maxResults, nextToken)
}

// UpdateInboundConnector changes a connector's name, description, type or status.
func (b *InMemoryBackend) UpdateInboundConnector(
	id string,
	name, description *string,
	connectorType, status string,
) (*InboundConnector, error) {
	if connectorType != "" && connectorType != inboundConnectorTypeQuickDesktop {
		return nil, fmt.Errorf("%w: InboundConnectorType must be %s", ErrValidation, inboundConnectorTypeQuickDesktop)
	}

	if status != "" && status != inboundConnectorEnabled && status != inboundConnectorDisabled {
		return nil, fmt.Errorf("%w: InboundConnectorStatus %q is not valid", ErrValidation, status)
	}

	b.mu.Lock("UpdateInboundConnector")
	defer b.mu.Unlock()

	c, ok := b.inboundConnectors.Get(inboundConnectorKey(b.accountID, id))
	if !ok {
		return nil, fmt.Errorf("%w: inbound connector %s not found", ErrInboundConnectorNotFound, id)
	}

	if name != nil {
		c.Name = *name
	}

	if description != nil {
		c.Description = *description
	}

	if connectorType != "" {
		c.ConnectorType = connectorType
	}

	if status != "" {
		c.Status = status
	}

	c.UpdatedAt = time.Now().UTC()

	return cloneConnector(c), nil
}

// DeleteInboundConnector removes a connector.
func (b *InMemoryBackend) DeleteInboundConnector(id string) error {
	b.mu.Lock("DeleteInboundConnector")
	defer b.mu.Unlock()

	key := inboundConnectorKey(b.accountID, id)

	c, ok := b.inboundConnectors.Get(key)
	if !ok {
		return fmt.Errorf("%w: inbound connector %s not found", ErrInboundConnectorNotFound, id)
	}

	b.inboundConnectors.Delete(key)
	delete(b.tags, c.Arn)

	return nil
}

// ListInboundConnectorApplicationAssociations lists the applications a connector is associated with.
func (b *InMemoryBackend) ListInboundConnectorApplicationAssociations(
	id string,
	maxResults int32,
	nextToken string,
) ([]storedConnectorAssociation, string, error) {
	b.mu.RLock("ListInboundConnectorApplicationAssociations")
	defer b.mu.RUnlock()

	c, ok := b.inboundConnectors.Get(inboundConnectorKey(b.accountID, id))
	if !ok {
		return nil, "", fmt.Errorf("%w: inbound connector %s not found", ErrInboundConnectorNotFound, id)
	}

	all := slices.Clone(c.Associations)
	sort.Slice(all, func(i, j int) bool { return all[i].ApplicationArn < all[j].ApplicationArn })

	page, next := paginateOffset(all, maxResults, nextToken)

	return page, next, nil
}

// UpdateInboundConnectorApplicationAssociations associates and disassociates applications.
// Every ARN must name an existing application; the call changes nothing when one does not.
func (b *InMemoryBackend) UpdateInboundConnectorApplicationAssociations(
	id string,
	associate, disassociate []string,
) error {
	b.mu.Lock("UpdateInboundConnectorApplicationAssociations")
	defer b.mu.Unlock()

	c, ok := b.inboundConnectors.Get(inboundConnectorKey(b.accountID, id))
	if !ok {
		return fmt.Errorf("%w: inbound connector %s not found", ErrInboundConnectorNotFound, id)
	}

	known := make(map[string]bool, b.accessControlApps.Len())
	for _, a := range b.accessControlApps.All() {
		known[a.Arn] = true
	}

	for _, a := range associate {
		if !known[a] {
			return fmt.Errorf("%w: access control application %s not found", ErrAccessControlApplicationNotFound, a)
		}
	}

	now := time.Now().UTC()

	for _, a := range associate {
		if !slices.ContainsFunc(
			c.Associations,
			func(x storedConnectorAssociation) bool { return x.ApplicationArn == a },
		) {
			c.Associations = append(c.Associations, storedConnectorAssociation{ApplicationArn: a, CreatedAt: now})
		}
	}

	c.Associations = slices.DeleteFunc(c.Associations, func(x storedConnectorAssociation) bool {
		return slices.Contains(disassociate, x.ApplicationArn)
	})
	c.UpdatedAt = now

	return nil
}
