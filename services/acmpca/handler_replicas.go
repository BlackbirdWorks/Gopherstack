package acmpca

import (
	"context"
	"encoding/json/v2"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	svcTags "github.com/blackbirdworks/gopherstack/pkgs/tags"
)

type replicaWire struct {
	Arn           string `json:"Arn,omitempty"`
	Region        string `json:"Region,omitempty"`
	Status        string `json:"Status,omitempty"`
	FailureReason string `json:"FailureReason,omitempty"`
}

type failedReplicaWire struct {
	FailureReason string `json:"FailureReason"`
	Message       string `json:"Message"`
	Region        string `json:"Region"`
}

type createReplicaInput struct {
	CertificateAuthorityArn string       `json:"CertificateAuthorityArn"`
	ReplicaRegion           string       `json:"ReplicaRegion"`
	IdempotencyToken        string       `json:"IdempotencyToken"`
	Tags                    []svcTags.KV `json:"Tags"`
}

type batchReplicaEntry struct {
	IdempotencyToken string       `json:"IdempotencyToken"`
	ReplicaRegion    string       `json:"ReplicaRegion"`
	Tags             []svcTags.KV `json:"Tags"`
}

type batchCreateReplicaInput struct {
	CertificateAuthorityArn string              `json:"CertificateAuthorityArn"`
	Replicas                []batchReplicaEntry `json:"Replicas"`
}

type listReplicasInput struct {
	CertificateAuthorityArn string `json:"CertificateAuthorityArn"`
	NextToken               string `json:"NextToken"`
	MaxResults              int    `json:"MaxResults"`
}

type associationInput struct {
	CertificateAuthorityArn string `json:"CertificateAuthorityArn"`
	AssociatedResourceArn   string `json:"AssociatedResourceArn"`
}

type listAssociationsInput struct {
	CertificateAuthorityArn string `json:"CertificateAuthorityArn"`
	NextToken               string `json:"NextToken"`
	MaxResults              int    `json:"MaxResults"`
}

type associationWire struct {
	AssociatedResourceArn   string `json:"AssociatedResourceArn"`
	CertificateAuthorityArn string `json:"CertificateAuthorityArn"`
	CreatedAt               int64  `json:"CreatedAt"`
}

func tagMap(tags []svcTags.KV) map[string]string {
	m := make(map[string]string, len(tags))
	for _, t := range tags {
		m[t.Key] = t.Value
	}

	return m
}

func toReplicaWire(r Replica) replicaWire {
	return replicaWire{Arn: r.ARN, Region: r.Region, Status: r.Status}
}

func (h *Handler) jsonCreateReplica(ctx context.Context, body []byte) (any, error) {
	var in createReplicaInput
	if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
		return nil, ErrInvalidArn
	}

	tags := tagMap(in.Tags)

	r, err := h.Backend.CreateCertificateAuthorityReplica(ctx, in.CertificateAuthorityArn, ReplicaRequest{
		Region: in.ReplicaRegion, IdempotencyToken: in.IdempotencyToken, Tags: tags,
	})
	if err != nil {
		return nil, err
	}

	h.setTags(r.ARN, tags)

	w := toReplicaWire(r)

	return map[string]any{"Replica": w}, nil
}

func (h *Handler) jsonBatchCreateReplicas(ctx context.Context, body []byte) (any, error) {
	var in batchCreateReplicaInput
	if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
		return nil, ErrInvalidArn
	}

	reqs := make([]ReplicaRequest, 0, len(in.Replicas))
	for _, e := range in.Replicas {
		reqs = append(reqs, ReplicaRequest{
			Region: e.ReplicaRegion, IdempotencyToken: e.IdempotencyToken, Tags: tagMap(e.Tags),
		})
	}

	ok, failed, err := h.Backend.BatchCreateCertificateAuthorityReplica(ctx, in.CertificateAuthorityArn, reqs)
	if err != nil {
		return nil, err
	}

	successful := make([]replicaWire, 0, len(ok))
	for _, r := range ok {
		successful = append(successful, toReplicaWire(r))

		for _, req := range reqs {
			if req.Region == r.Region {
				h.setTags(r.ARN, req.Tags)
			}
		}
	}

	failures := make([]failedReplicaWire, 0, len(failed))
	for _, f := range failed {
		failures = append(failures, failedReplicaWire{FailureReason: f.Reason, Message: f.Message, Region: f.Region})
	}

	return map[string]any{"Successful": successful, "Failed": failures}, nil
}

func (h *Handler) jsonListReplicas(ctx context.Context, body []byte) (any, error) {
	var in listReplicasInput
	if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
		return nil, ErrInvalidArn
	}

	p, err := h.Backend.ListCertificateAuthorityReplicas(ctx, in.CertificateAuthorityArn, in.NextToken, in.MaxResults)
	if err != nil {
		return nil, err
	}

	replicas := make([]replicaWire, 0, len(p.Data))
	for _, r := range p.Data {
		replicas = append(replicas, toReplicaWire(r))
	}

	out := map[string]any{"Replicas": replicas}
	if p.Next != "" {
		out["NextToken"] = p.Next
	}

	return out, nil
}

func (h *Handler) jsonCreateAssociation(ctx context.Context, body []byte) (any, error) {
	var in associationInput
	if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
		return nil, ErrInvalidArn
	}

	if err := h.Backend.CreateCertificateAuthorityAssociation(
		ctx, in.CertificateAuthorityArn, in.AssociatedResourceArn); err != nil {
		return nil, err
	}

	return struct{}{}, nil
}

func (h *Handler) jsonDeleteAssociation(ctx context.Context, body []byte) (any, error) {
	var in associationInput
	if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
		return nil, ErrInvalidArn
	}

	if err := h.Backend.DeleteCertificateAuthorityAssociation(
		ctx, in.CertificateAuthorityArn, in.AssociatedResourceArn); err != nil {
		return nil, err
	}

	return struct{}{}, nil
}

func (h *Handler) jsonListAssociations(ctx context.Context, body []byte) (any, error) {
	var in listAssociationsInput
	if err := json.Unmarshal(body, &in, jsonx.V1()); err != nil {
		return nil, ErrInvalidArn
	}

	p, affiliation, err := h.Backend.ListCertificateAuthorityAssociations(
		ctx, in.CertificateAuthorityArn, in.NextToken, in.MaxResults)
	if err != nil {
		return nil, err
	}

	assocs := make([]associationWire, 0, len(p.Data))
	for _, a := range p.Data {
		assocs = append(assocs, associationWire{
			AssociatedResourceArn: a.ResourceARN, CertificateAuthorityArn: a.CAARN, CreatedAt: a.CreatedAt.Unix(),
		})
	}

	out := map[string]any{"Associations": assocs}
	if p.Next != "" {
		out["NextToken"] = p.Next
	}

	if affiliation != "" {
		out["ServiceAffiliation"] = serviceAffiliationWire{ServiceAffiliationCode: affiliation}
	}

	return out, nil
}
