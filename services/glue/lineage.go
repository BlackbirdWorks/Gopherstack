package glue

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

const (
	lineageTypeRun     = "RUN"
	lineageTypeDataset = "DATASET"
)

// LineageNode is one run or dataset in the lineage graph.
type LineageNode struct {
	ID               string            `json:"Id"`
	TypeName         string            `json:"TypeName"`
	Name             string            `json:"Name,omitempty"`
	Description      string            `json:"Description,omitempty"`
	SourceIdentifier string            `json:"SourceIdentifier"`
	Upstream         []string          `json:"Upstream,omitempty"`
	Downstream       []string          `json:"Downstream,omitempty"`
	Forms            []LineageFormItem `json:"Forms,omitempty"`
	EventTimestamp   float64           `json:"EventTimestamp,omitempty"`
}

// LineageFormItem is one metadata form attached to a node.
type LineageFormItem struct {
	TypeName string `json:"TypeName"`
	Content  string `json:"Content"`
}

func lineageNodeKeyFn(v *LineageNode) string { return v.ID }

type openLineageDataset struct {
	Facets    map[string]jsontext.Value `json:"facets"`
	Namespace string                    `json:"namespace"`
	Name      string                    `json:"name"`
}

type openLineageEvent struct {
	Run *struct {
		Facets map[string]jsontext.Value `json:"facets"`
		RunID  string                    `json:"runId"`
	} `json:"run"`
	Job *struct {
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	} `json:"job"`
	Dataset   *openLineageDataset  `json:"dataset"`
	EventTime string               `json:"eventTime"`
	EventType string               `json:"eventType"`
	Inputs    []openLineageDataset `json:"inputs"`
	Outputs   []openLineageDataset `json:"outputs"`
}

func datasetSource(d openLineageDataset) string { return d.Namespace + "/" + d.Name }

func (b *InMemoryBackend) lineageNodeBySourceLocked(typeName, source string) *LineageNode {
	for _, n := range b.lineageNodes.All() {
		if n.TypeName == typeName && n.SourceIdentifier == source {
			return n
		}
	}

	return nil
}

func (b *InMemoryBackend) upsertLineageNodeLocked(typeName, source, name string, ts float64) *LineageNode {
	n := b.lineageNodeBySourceLocked(typeName, source)
	if n == nil {
		n = &LineageNode{ID: awsid.New("ln-"), TypeName: typeName, SourceIdentifier: source}
	}
	n.Name = name
	if ts != 0 {
		n.EventTimestamp = ts
	}
	b.lineageNodes.Put(n)

	return n
}

func linkLineage(from, to *LineageNode) {
	if !slices.Contains(from.Downstream, to.ID) {
		from.Downstream = append(from.Downstream, to.ID)
	}
	if !slices.Contains(to.Upstream, from.ID) {
		to.Upstream = append(to.Upstream, from.ID)
	}
}

func setDatasetForms(n *LineageNode, d openLineageDataset) {
	if len(d.Facets) == 0 {
		return
	}
	forms := make([]LineageFormItem, 0, len(d.Facets))
	for name, raw := range d.Facets {
		forms = append(forms, LineageFormItem{TypeName: name, Content: string(raw)})
	}
	slices.SortFunc(forms, func(a, c LineageFormItem) int { return strings.Compare(a.TypeName, c.TypeName) })
	n.Forms = forms
}

func parseLineageEvent(raw string) (*openLineageEvent, float64, error) {
	var ev openLineageEvent
	if err := json.Unmarshal([]byte(raw), &ev, jsonx.V1()); err != nil {
		return nil, 0, fmt.Errorf("%w: Event is not valid OpenLineage JSON", ErrValidation)
	}

	var ts float64
	if ev.EventTime != "" {
		t, err := time.Parse(time.RFC3339Nano, ev.EventTime)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: eventTime must be an RFC 3339 timestamp", ErrValidation)
		}
		ts = awstime.Epoch(t)
	}

	isRun := ev.Run != nil || ev.Job != nil
	isDataset := ev.Dataset != nil
	if isRun == isDataset {
		return nil, 0, fmt.Errorf("%w: Event must be a run event or a dataset event", ErrValidation)
	}
	if isRun && (ev.Run == nil || ev.Run.RunID == "" || ev.Job == nil || ev.Job.Name == "") {
		return nil, 0, fmt.Errorf("%w: a run event needs run.runId and job.name", ErrValidation)
	}
	if isDataset && ev.Dataset.Name == "" {
		return nil, 0, fmt.Errorf("%w: a dataset event needs dataset.name", ErrValidation)
	}

	return &ev, ts, nil
}

// PostLineageEvent folds an OpenLineage run or dataset event into the lineage graph.
func (b *InMemoryBackend) PostLineageEvent(event string) error {
	ev, ts, err := parseLineageEvent(event)
	if err != nil {
		return err
	}

	b.mu.Lock("PostLineageEvent")
	defer b.mu.Unlock()

	if ev.Dataset != nil {
		n := b.upsertLineageNodeLocked(lineageTypeDataset, datasetSource(*ev.Dataset), ev.Dataset.Name, ts)
		setDatasetForms(n, *ev.Dataset)

		return nil
	}

	run := b.upsertLineageNodeLocked(lineageTypeRun, ev.Run.RunID, ev.Job.Name, ts)
	run.Description = ev.EventType
	for _, d := range ev.Inputs {
		n := b.upsertLineageNodeLocked(lineageTypeDataset, datasetSource(d), d.Name, 0)
		setDatasetForms(n, d)
		linkLineage(n, run)
	}
	for _, d := range ev.Outputs {
		n := b.upsertLineageNodeLocked(lineageTypeDataset, datasetSource(d), d.Name, 0)
		setDatasetForms(n, d)
		linkLineage(run, n)
	}

	return nil
}

// GetLineageNode finds a node by its id or source identifier.
func (b *InMemoryBackend) GetLineageNode(identifier string) (*LineageNode, error) {
	b.mu.RLock("GetLineageNode")
	defer b.mu.RUnlock()

	n, ok := b.lineageNodes.Get(identifier)
	if !ok {
		for _, c := range b.lineageNodes.All() {
			if c.SourceIdentifier == identifier {
				n = c

				break
			}
		}
	}
	if n == nil {
		return nil, fmt.Errorf("%w: lineage node %q", ErrNotFound, identifier)
	}

	cp := *n
	cp.Upstream = slices.Clone(n.Upstream)
	cp.Downstream = slices.Clone(n.Downstream)
	cp.Forms = slices.Clone(n.Forms)

	return &cp, nil
}
