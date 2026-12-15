package s3vectors

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/blackbirdworks/gopherstack/pkgs/page"
)

const (
	statusActive   = "ACTIVE"
	statusBuilding = "BUILDING"

	textBackfillDelay = 30 * time.Second
	bm25K1            = 1.2
	bm25B             = 0.75
	bm25Half          = 0.5
	rrfK              = 60.0
)

func textLanguages() []string {
	return []string{"en", "fr", "es", "pt", "it", "de", "nl", "zh", "ja", "ko"}
}

// TextSearchEntry is one full-text searchable metadata key of an index.
type TextSearchEntry struct {
	Ready       time.Time `json:"ready"`
	MetadataKey string    `json:"metadataKey"`
	Language    string    `json:"language,omitempty"`
}

type textSearchWire struct {
	MetadataKey string `json:"metadataKey"`
	Language    string `json:"language,omitempty"`
	Status      string `json:"status,omitempty"`
}

type textSearchKeyWire struct {
	MetadataKey string `json:"metadataKey"`
}

type metadataAddWire struct {
	TextSearchConfigurations []textSearchWire `json:"textSearchConfigurations"`
}

type metadataDeleteWire struct {
	TextSearchConfigurations []textSearchKeyWire `json:"textSearchConfigurations"`
}

type updateMetadataIn struct {
	Add    *metadataAddWire    `json:"add"`
	Delete *metadataDeleteWire `json:"delete"`
	indexRef
}

func (e TextSearchEntry) status(now time.Time) string {
	if now.Before(e.Ready) {
		return statusBuilding
	}

	return statusActive
}

func (ix *Index) textEntry(key string) (TextSearchEntry, bool) {
	for _, e := range ix.TextSearch {
		if e.MetadataKey == key {
			return e, true
		}
	}

	return TextSearchEntry{}, false
}

func validateTextKey(key string) error {
	if key == "" || len(key) > maxNameLen {
		return invalid("text search metadata keys must be 1-%d characters", maxNameLen)
	}

	return nil
}

func validateTextLanguage(lang string) error {
	if lang != "" && !slices.Contains(textLanguages(), lang) {
		return invalid("language must be one of %s", strings.Join(textLanguages(), ", "))
	}

	return nil
}

func newTextEntries(cfgs []textSearchWire, ready time.Time) ([]TextSearchEntry, error) {
	out := make([]TextSearchEntry, 0, len(cfgs))

	for _, c := range cfgs {
		if err := validateTextKey(c.MetadataKey); err != nil {
			return nil, err
		}

		if err := validateTextLanguage(c.Language); err != nil {
			return nil, err
		}

		if slices.ContainsFunc(out, func(e TextSearchEntry) bool { return e.MetadataKey == c.MetadataKey }) {
			return nil, invalid("text search metadata key %q is listed twice", c.MetadataKey)
		}

		out = append(out, TextSearchEntry{MetadataKey: c.MetadataKey, Language: c.Language, Ready: ready})
	}

	return out, nil
}

func (b *InMemoryBackend) updateMetadataConfiguration(sc scope, in *updateMetadataIn) (any, error) {
	if (in.Add == nil) == (in.Delete == nil) {
		return nil, invalid("specify exactly one of add or delete")
	}

	b.mu.Lock("updateMetadataConfiguration")
	defer b.mu.Unlock()

	_, ix, err := b.resolveIndex(sc, in.indexRef)
	if err != nil {
		return nil, err
	}

	if ix.Mode != modeEnhanced {
		return nil, invalid("text search configurations require a vector index in ENHANCED mode")
	}

	if in.Add != nil {
		err = b.addTextSearch(ix, in.Add.TextSearchConfigurations)
	} else {
		err = deleteTextSearch(ix, in.Delete.TextSearchConfigurations)
	}

	if err != nil {
		return nil, err
	}

	return map[string]any{"indexArn": ix.ARN}, nil
}

func (b *InMemoryBackend) addTextSearch(ix *Index, cfgs []textSearchWire) error {
	if len(cfgs) == 0 {
		return invalid("add.textSearchConfigurations must not be empty")
	}

	ready := time.Time{}
	if len(b.setOf(ix).Vectors) > 0 {
		ready = b.now().Add(textBackfillDelay)
	}

	entries, err := newTextEntries(cfgs, ready)
	if err != nil {
		return err
	}

	for _, e := range entries {
		if _, dup := ix.textEntry(e.MetadataKey); dup {
			return conflict("Metadata key %q already has a text search configuration", e.MetadataKey)
		}
	}

	ix.TextSearch = append(ix.TextSearch, entries...)

	return nil
}

func deleteTextSearch(ix *Index, keys []textSearchKeyWire) error {
	if len(keys) == 0 {
		return invalid("delete.textSearchConfigurations must not be empty")
	}

	for _, k := range keys {
		if _, ok := ix.textEntry(k.MetadataKey); !ok {
			return notFound("Metadata key %q has no text search configuration", k.MetadataKey)
		}
	}

	ix.TextSearch = slices.DeleteFunc(slices.Clone(ix.TextSearch), func(e TextSearchEntry) bool {
		return slices.ContainsFunc(keys, func(k textSearchKeyWire) bool { return k.MetadataKey == e.MetadataKey })
	})

	return nil
}

type queryText struct {
	MetadataKey string `json:"metadataKey"`
	Text        string `json:"text"`
}

func validateQueryTexts(ix *Index, texts []queryText, now time.Time) error {
	seen := map[string]bool{}

	for _, t := range texts {
		if t.MetadataKey == "" || t.Text == "" {
			return invalid("each queryTexts entry needs a metadataKey and text")
		}

		if seen[t.MetadataKey] {
			return invalid("queryTexts targets metadata key %q more than once", t.MetadataKey)
		}

		seen[t.MetadataKey] = true

		e, ok := ix.textEntry(t.MetadataKey)
		if !ok {
			return invalid("metadata key %q is not configured for text search", t.MetadataKey)
		}

		if e.status(now) != statusActive {
			return invalid("the text search configuration for %q is still building", t.MetadataKey)
		}
	}

	return nil
}

func tokenize(s string) []string {
	return strings.FieldsFunc(
		strings.ToLower(s),
		func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) },
	)
}

type bm25Corpus struct {
	df    map[string]int
	docs  map[string][]string
	n     int
	avgDL float64
}

func buildCorpus(vs *VectorSet, key string) *bm25Corpus {
	c := &bm25Corpus{df: map[string]int{}, docs: map[string][]string{}}
	total := 0

	for vk, v := range vs.Vectors {
		s, ok := v.Meta[key].(string)
		if !ok {
			continue
		}

		toks := tokenize(s)
		c.docs[vk] = toks
		total += len(toks)

		uniq := map[string]bool{}
		for _, t := range toks {
			if !uniq[t] {
				uniq[t] = true
				c.df[t]++
			}
		}
	}

	c.n = len(c.docs)
	if c.n > 0 {
		c.avgDL = float64(total) / float64(c.n)
	}

	return c
}

func (c *bm25Corpus) score(docKey string, terms []string) float64 {
	doc := c.docs[docKey]
	if len(doc) == 0 || c.avgDL == 0 {
		return 0
	}

	tf := map[string]int{}
	for _, t := range doc {
		tf[t]++
	}

	var sum float64

	for _, t := range terms {
		f := float64(tf[t])
		if f == 0 {
			continue
		}

		df := float64(c.df[t])
		idf := math.Log(1 + (float64(c.n)-df+bm25Half)/(df+bm25Half))
		sum += idf * f * (bm25K1 + 1) / (f + bm25K1*(1-bm25B+bm25B*float64(len(doc))/c.avgDL))
	}

	return sum
}

type textHit struct {
	vec    *Vector
	bm25   map[string]float64
	fused  float64
	dist   float64
	hasVec bool
	total  float64
}

// rankText returns filtered matches ordered by BM25 (text only) or reciprocal rank fusion (hybrid).
func (b *InMemoryBackend) rankText(ix *Index, in *queryIn, match matcher) []*textHit {
	vs := b.setOf(ix)
	hits := map[string]*textHit{}

	for _, q := range in.QueryTexts {
		corpus := buildCorpus(vs, q.MetadataKey)
		terms := tokenize(q.Text)

		for vk, v := range vs.Vectors {
			if !match(v.Meta) {
				continue
			}

			s := corpus.score(vk, terms)
			if s <= 0 {
				continue
			}

			h := hits[vk]
			if h == nil {
				h = &textHit{vec: v, bm25: map[string]float64{}}
				hits[vk] = h
			}

			h.bm25[q.MetadataKey] = s
			h.total += s
		}
	}

	if len(in.QueryVector.Float32) > 0 {
		return b.fuse(ix, in, vs, match, hits)
	}

	out := make([]*textHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, h)
	}

	slices.SortFunc(out, func(x, y *textHit) int {
		return cmp.Or(cmp.Compare(y.total, x.total), cmp.Compare(x.vec.Key, y.vec.Key))
	})

	return out
}

func (b *InMemoryBackend) fuse(
	ix *Index,
	in *queryIn,
	vs *VectorSet,
	match matcher,
	hits map[string]*textHit,
) []*textHit {
	textRank := make([]*textHit, 0, len(hits))
	for _, h := range hits {
		textRank = append(textRank, h)
	}

	slices.SortFunc(textRank, func(x, y *textHit) int {
		return cmp.Or(cmp.Compare(y.total, x.total), cmp.Compare(x.vec.Key, y.vec.Key))
	})

	for i, h := range textRank {
		h.fused += 1 / (rrfK + float64(i+1))
	}

	vecRank := b.rank(ix, &queryIn{QueryVector: in.QueryVector}, match)
	for i, s := range vecRank {
		h := hits[s.vec.Key]
		if h == nil {
			h = &textHit{vec: vs.Vectors[s.vec.Key], bm25: map[string]float64{}}
			hits[s.vec.Key] = h
		}

		h.hasVec, h.dist = true, s.dist
		h.fused += 1 / (rrfK + float64(i+1))
	}

	out := make([]*textHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, h)
	}

	slices.SortFunc(out, func(x, y *textHit) int {
		return cmp.Or(cmp.Compare(y.fused, x.fused), cmp.Compare(x.vec.Key, y.vec.Key))
	})

	return out
}

type bm25ScoreWire struct {
	MetadataKey string  `json:"metadataKey"`
	Score       float32 `json:"score"`
}

type queryScoresWire struct {
	Fused          *float32        `json:"fused,omitempty"`
	VectorDistance *float32        `json:"vectorDistance,omitempty"`
	Bm25Scores     []bm25ScoreWire `json:"bm25Scores,omitempty"`
}

func (h *textHit) scores(texts []queryText, hybrid bool) *queryScoresWire {
	out := &queryScoresWire{}

	for _, q := range texts {
		if s, ok := h.bm25[q.MetadataKey]; ok {
			out.Bm25Scores = append(out.Bm25Scores, bm25ScoreWire{MetadataKey: q.MetadataKey, Score: float32(s)})
		}
	}

	if hybrid {
		f := float32(h.fused)
		out.Fused = &f

		if h.hasVec {
			d := float32(h.dist)
			out.VectorDistance = &d
		}
	}

	return out
}

func (b *InMemoryBackend) queryText(ix *Index, in *queryIn, match matcher) any {
	hits := b.rankText(ix, in, match)
	hits = hits[:min(len(hits), *in.TopK)]
	hybrid := len(in.QueryVector.Float32) > 0
	pg := page.New(hits, in.NextToken, maxQueryPage, maxQueryPage)
	out := make([]queryVector, 0, len(pg.Data))

	for _, h := range pg.Data {
		q := queryVector{Key: h.vec.Key}
		if in.ReturnDistance && h.hasVec {
			d := float32(h.dist)
			q.Distance = &d
		}

		if in.ReturnMetadata && h.vec.Meta != nil {
			q.Metadata = h.vec.Meta
		}

		if in.ReturnScores {
			q.Scores = h.scores(in.QueryTexts, hybrid)
		}

		out = append(out, q)
	}

	resp := map[string]any{keyVectors: out, "distanceMetric": ix.DistanceMetric}
	if pg.Next != "" {
		resp["nextToken"] = pg.Next
	}

	return resp
}
