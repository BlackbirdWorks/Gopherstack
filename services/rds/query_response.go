package rds

import (
	"encoding/xml"
	"fmt"
	"slices"
	"sort"
	"time"
)

type namedValue struct {
	value any
	name  string
}

func nv(name string, v any) namedValue { return namedValue{name: name, value: v} }

// queryResult renders <ActionResponse><ActionResult>children...</ActionResult></ActionResponse>.
type queryResult struct {
	action   string
	children []namedValue
}

func newQueryResult(action string, kids ...namedValue) *queryResult {
	return &queryResult{action: action, children: kids}
}

func (q *queryResult) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	root := xml.StartElement{
		Name: xml.Name{Local: q.action + "Response"},
		Attr: []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: rdsXMLNS}},
	}
	result := xml.StartElement{Name: xml.Name{Local: q.action + "Result"}}

	if err := e.EncodeToken(root); err != nil {
		return err
	}
	if err := e.EncodeToken(result); err != nil {
		return err
	}
	for _, c := range q.children {
		if err := e.EncodeElement(c.value, xml.StartElement{Name: xml.Name{Local: c.name}}); err != nil {
			return err
		}
	}
	if err := e.EncodeToken(result.End()); err != nil {
		return err
	}

	return e.EncodeToken(root.End())
}

// xmlItems encodes each item as a child named member.
type xmlItems[T any] struct {
	member string
	items  []T
}

func items[T any](member string, xs []T) xmlItems[T] { return xmlItems[T]{member: member, items: xs} }

func (l xmlItems[T]) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	for _, it := range l.items {
		if err := e.EncodeElement(it, xml.StartElement{Name: xml.Name{Local: l.member}}); err != nil {
			return err
		}
	}

	return e.EncodeToken(start.End())
}

func listResult[T any](action, listName, member string, xs []T, marker string) *queryResult {
	kids := []namedValue{nv(listName, items(member, xs))}
	if marker != "" {
		kids = append(kids, nv("Marker", marker))
	}

	return newQueryResult(action, kids...)
}

type xmlEntry struct {
	Key   string `xml:"key"`
	Value string `xml:"value"`
}

type xmlEntryMap struct {
	Entries []xmlEntry `xml:"entry"`
}

func toEntryMap(m map[string]string) *xmlEntryMap {
	if len(m) == 0 {
		return nil
	}
	out := &xmlEntryMap{Entries: make([]xmlEntry, 0, len(m))}
	for k, v := range m {
		out.Entries = append(out.Entries, xmlEntry{Key: k, Value: v})
	}
	sort.Slice(out.Entries, func(i, j int) bool { return out.Entries[i].Key < out.Entries[j].Key })

	return out
}

func xmlTags(tags []Tag) *xmlTagList {
	if len(tags) == 0 {
		return nil
	}

	return &xmlTagList{Members: tagsToKV(tags)}
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}

type xmlRestoreWindow struct {
	EarliestTime string `xml:"EarliestTime,omitempty"`
	LatestTime   string `xml:"LatestTime,omitempty"`
}

func checkFilterNames(filters map[string][]string, allowed ...string) error {
	for name, vals := range filters {
		if !slices.Contains(allowed, name) || len(vals) == 0 {
			return fmt.Errorf("%w: unsupported or empty filter %q", ErrInvalidParameter, name)
		}
	}

	return nil
}
