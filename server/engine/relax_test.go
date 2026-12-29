package engine

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestCleanQuery(t *testing.T) {
	for in, want := range map[string]string{
		"‘‘etarahi, bhante, bhikkhū": "etarahi bhante bhikkhū", "aha’meko": "ahameko", "āgantukehi8": "āgantukehi",
		"cak\u200bkhumā": "cakkhumā", "*ssa dha?ma": "*ssa dha?ma", "(dīgha.aṭṭha.)": "dīgha aṭṭha", " . ": "",
	} {
		if got := cleanQuery(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func fts(t *testing.T, e *Engine, p MapParams) *FtsResult {
	t.Helper()
	p["pageSize"] = "5"
	r, err := e.Call(ctx, "fts", p)
	if err != nil {
		t.Fatalf("%v: %v", p, err)
	}
	return r.(*FtsResult)
}

func TestFtsRelax(t *testing.T) {
	e := fixture(t)
	// what is found is not changed by relax
	plain, same := fts(t, e, MapParams{"q": "evaṃ me sutaṃ", "phrase": "1"}), fts(t, e, MapParams{"q": "evaṃ me sutaṃ", "phrase": "1", "relax": "1"})
	if plain.Total == 0 || plain.Total != same.Total || same.Relaxed != nil || same.Suggest != nil {
		t.Fatalf("plain %d, relax %d %v %v", plain.Total, same.Total, same.Relaxed, same.Suggest)
	}
	for _, c := range []struct {
		q    string
		want []string
	}{
		{"bhīkkhave", []string{"marks"}},                                      // wrong diacritics
		{"sutaṃ evaṃ", []string{"near"}},                                      // the words, not the phrase
		{"sūtaṃ evaṃ", []string{"marks", "near"}},                             // both
		{"evaṃ me sutaṃ ekaṃ samayaṃ bhagavā x x x x", []string{"first", ""}}, // more than 8 words, not together
	} {
		p := MapParams{"q": c.q, "phrase": "1"}
		if len(strings.Fields(c.q)) <= maxTerms {
			if r := fts(t, e, p); len(r.Combos) != 0 {
				t.Errorf("%s: found without relax", c.q)
			}
		}
		p["relax"] = "1"
		r := fts(t, e, p)
		if c.want[len(c.want)-1] == "" {
			if len(r.Combos) != 0 || r.Relaxed != nil {
				t.Errorf("%s: %v %v", c.q, r.Combos, r.Relaxed)
			}
			continue
		}
		if len(r.Combos) == 0 || len(r.Hits) == 0 || !slices.Equal(r.Relaxed, c.want) {
			t.Errorf("%s: %d forms, %v, want %v", c.q, len(r.Combos), r.Relaxed, c.want)
			continue
		}
		// the hits of a text of a relaxed search
		p["group"] = r.Groups[0].Key
		if g := fts(t, e, p); g.Total != r.Groups[0].Count {
			t.Errorf("%s: %d hits in the group, want %d", c.q, g.Total, r.Groups[0].Count)
		}
	}
	if _, err := e.Call(ctx, "fts", MapParams{"q": "a b c d e f g h i"}); ErrorCode(err) != "bad_request" {
		t.Errorf("9 words without relax: %v", err)
	}
}

func TestFtsStops(t *testing.T) {
	e := fixture(t)
	// syllables are not searched near each other
	if r := fts(t, e, MapParams{"q": "ti na sa ka", "phrase": "1", "relax": "1"}); slices.Contains(r.Relaxed, "near") {
		t.Errorf("fragments: %v", r.Relaxed)
	}
	if _, err := e.Call(ctx, "fts", MapParams{"q": "pa na pa ṭha ma ma ha ā sa ṅa gī ti", "phrase": "1", "relax": "1"}); ErrorCode(err) != "bad_request" {
		t.Errorf("a sentence of syllables: %v", err)
	}
	// a search whose visitor left is not kept as an answer
	gone, cancel := context.WithCancel(ctx)
	cancel()
	q := FtsQuery{Terms: []string{"evaṃ", "sutaṃ"}, Distance: 10}
	if _, err := e.Fts(gone, q); err == nil {
		t.Error("a cancelled search has an answer")
	}
	if r, err := e.Fts(ctx, q); err != nil || len(r.Combos) == 0 {
		t.Errorf("after a cancelled search: %v %v", r, err)
	}
}

func TestSuggest(t *testing.T) {
	e := fixture(t)
	for q, want := range map[string]string{"bikkhave": "bhikkhave", "bhikhave": "bhikkhave", "bikkhave samayaṃ": ""} {
		r := fts(t, e, MapParams{"q": q, "phrase": "1", "relax": "1"})
		if want != "" && !slices.Contains(r.Suggest, want) {
			t.Errorf("%s: %v, want %s", q, r.Suggest, want)
		}
		for _, s := range r.Suggest { // a suggestion finds something
			if x := fts(t, e, MapParams{"q": s, "phrase": "1", "relax": "1"}); len(x.Combos) == 0 {
				t.Errorf("%s: %s finds nothing", q, s)
			}
		}
	}
	if s, err := e.suggest(ctx, "xqz", false); err != nil || s != nil {
		t.Errorf("a short word: %v %v", s, err)
	}
}

func TestDictSearch(t *testing.T) {
	e := fixture(t)
	get := func(w string, dicts ...string) *DictResult {
		t.Helper()
		r, err := e.DictSearch(ctx, w, dicts, 100)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// a headword: as Dictionary
	d, _ := e.Dictionary(ctx, "dhamma", nil, 100)
	if r := get("dhamma"); r.Inflected || len(r.Entries) != len(d.Entries) || len(r.Dpd) != len(d.Dpd) {
		t.Errorf("dhamma: %d entries of %d", len(r.Entries), len(d.Entries))
	}
	r := get("dhammassa,")
	if len(r.Dpd) == 0 || !strings.HasPrefix(r.Dpd[0].Lemma, "dhamma") || len(r.Grammar) == 0 || len(r.Entries) == 0 {
		t.Errorf("dhammassa: %+v", r)
	}
	if r := get("dhammassa", "en-pts", "dpd"); !r.Inflected || len(r.Entries) == 0 {
		t.Errorf("no headword of the PTS dictionary: %+v", r)
	}
	for _, x := range get("dhammassa", "en-pts").Entries {
		if x.Dict != "en-pts" {
			t.Errorf("dict filter: %s", x.Dict)
		}
	}
	if r := get("dhmma"); !slices.Contains(r.Suggest, "dhamma") {
		t.Errorf("dhmma: %v", r.Suggest)
	}
	if r := get("xqzzv"); !r.empty() || len(r.Suggest) != 0 {
		t.Errorf("xqzzv: %+v", r)
	}
	if r := get("..."); !r.empty() {
		t.Errorf("no letters: %+v", r)
	}
}

func TestTitleSpellings(t *testing.T) {
	e := fixture(t)
	for _, q := range []string{"brahmajālasūtraya", "brahmajālasūtra", "brahmajāla sutta", "brahmājala", "brahmajāla."} {
		hits, err := e.Titles(ctx, q, []string{"mula"}, 10)
		if err != nil || len(hits) == 0 || hits[0].Key != "dn-1-1" {
			t.Errorf("%s: %v %v", q, hits, err)
		}
	}
	if hits, err := e.Titles(ctx, "xqzzv sutta", nil, 10); err != nil || hits == nil || len(hits) != 0 {
		t.Errorf("no title: %v %v", hits, err)
	}
}

// an exact search tells how much more there is without exact
func TestFtsInexact(t *testing.T) {
	e := fixture(t)
	call := func(p MapParams) *FtsResult {
		t.Helper()
		p["pageSize"], p["relax"] = "0", "1"
		v, err := e.Call(ctx, "fts", p)
		if err != nil {
			t.Fatal(err)
		}
		return v.(*FtsResult)
	}
	wide, exact := call(MapParams{"q": "bhikkhu"}), call(MapParams{"q": "bhikkhu", "exact": "1"})
	if wide.Inexact != 0 || exact.Inexact != freqOf(wide.Combos) || exact.Inexact <= freqOf(exact.Combos) {
		t.Errorf("wide %d exact %d of %d", wide.Inexact, exact.Inexact, freqOf(wide.Combos))
	}
	if r := call(MapParams{"q": "xqzzv", "exact": "1"}); r.Inexact != 0 {
		t.Errorf("nothing: %d", r.Inexact)
	}
}
