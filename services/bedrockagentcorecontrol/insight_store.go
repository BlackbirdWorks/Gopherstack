package bedrockagentcorecontrol

import (
	"net/http"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/arn"
)

const (
	insightStoreID        = "default"
	insightStoreARNType   = "agent-insight-store/"
	insightEnabled        = "ENABLED"
	insightDisabled       = "DISABLED"
	insightStatusActive   = "ACTIVE"
	insightStatusInactive = "INACTIVE"
	insightModeAWSOwned   = "AWS_OWNED_KMS_KEY"
	insightModeCustomer   = "CUSTOMER_MANAGED_KMS"
)

// AgentInsightStore is the account's default Agent Insight Store in one region.
type AgentInsightStore struct {
	Created     time.Time      `json:"created"`
	Updated     time.Time      `json:"updated"`
	Encryption  map[string]any `json:"encryption"`
	Key         string         `json:"key"`
	Enablement  string         `json:"enablement"`
	ClientToken string         `json:"clientToken,omitempty"`
}

func (b *InMemoryBackend) insightStoreOf(sc scope) *AgentInsightStore {
	key := sc.account + "|" + sc.region
	if s, ok := b.insightStores.Get(key); ok {
		return s
	}

	now := b.now()

	return &AgentInsightStore{
		Key:        key,
		Created:    now,
		Updated:    now,
		Enablement: insightEnabled,
		Encryption: map[string]any{"mode": insightModeAWSOwned},
	}
}

func insightStatus(s *AgentInsightStore) string {
	if s.Enablement == insightDisabled {
		return insightStatusInactive
	}

	return insightStatusActive
}

func insightStoreARN(sc scope) string {
	return arn.Build(arnService, sc.region, sc.account, insightStoreARNType+insightStoreID)
}

func insightStoreBody(sc scope, s *AgentInsightStore, withCreated bool) map[string]any {
	body := map[string]any{
		"agentInsightStoreArn":    insightStoreARN(sc),
		"agentInsightStoreId":     insightStoreID,
		"enablementStatus":        s.Enablement,
		"encryptionConfiguration": s.Encryption,
		"status":                  insightStatus(s),
		keyUpdatedAt:              fmtTime(s.Updated, ""),
	}
	if withCreated {
		body["createdAt"] = fmtTime(s.Created, "")
	}

	return body
}

func (b *InMemoryBackend) getAgentInsightStore(sc scope, _ string, in args) (*reply, error) {
	if id := in.str("agentInsightStoreId"); id != insightStoreID {
		return nil, notFound("agent insight store %q not found", id)
	}

	b.mu.RLock("getAgentInsightStore")
	defer b.mu.RUnlock()

	return &reply{status: http.StatusOK, body: insightStoreBody(sc, b.insightStoreOf(sc), true)}, nil
}

func (b *InMemoryBackend) listAgentInsightStores(sc scope, _ string, _ args) (*reply, error) {
	b.mu.RLock("listAgentInsightStores")
	defer b.mu.RUnlock()

	item := insightStoreBody(sc, b.insightStoreOf(sc), true)

	return &reply{status: http.StatusOK, body: map[string]any{"agentInsightStores": []any{item}}}, nil
}

func validateInsightEncryption(cfg map[string]any) error {
	switch strOf(cfg, "mode") {
	case insightModeCustomer:
		if !kmsARNPattern.MatchString(strOf(cfg, "kmsKeyArn")) {
			return invalid("encryptionConfiguration.kmsKeyArn must be a KMS key ARN for CUSTOMER_MANAGED_KMS")
		}
	case insightModeAWSOwned:
		if strOf(cfg, "kmsKeyArn") != "" {
			return invalid("encryptionConfiguration.kmsKeyArn is valid only for CUSTOMER_MANAGED_KMS")
		}
	default:
		return invalid("encryptionConfiguration.mode must be AWS_OWNED_KMS_KEY or CUSTOMER_MANAGED_KMS")
	}

	return nil
}

func (b *InMemoryBackend) updateAgentInsightStore(sc scope, _ string, in args) (*reply, error) {
	if id := in.str("agentInsightStoreId"); id != insightStoreID {
		return nil, notFound("agent insight store %q not found", id)
	}

	enablement := in.str("enablementStatus")
	cfg := in.obj("encryptionConfiguration")

	if cfg != nil {
		if err := validateInsightEncryption(cfg); err != nil {
			return nil, err
		}
	}

	b.mu.Lock("updateAgentInsightStore")
	defer b.mu.Unlock()

	cur := b.insightStoreOf(sc)
	token := in.str(keyClientToken)

	if token != "" && token == cur.ClientToken {
		return &reply{status: http.StatusOK, body: insightStoreBody(sc, cur, false)}, nil
	}

	next := *cur
	if enablement != "" {
		next.Enablement = enablement
	}

	if cfg != nil {
		next.Encryption = cfg
	}

	next.Updated = b.now()
	next.ClientToken = token
	b.insightStores.Put(&next)

	return &reply{status: http.StatusOK, body: insightStoreBody(sc, &next, false)}, nil
}

const keyUpdatedAt = "updatedAt"
