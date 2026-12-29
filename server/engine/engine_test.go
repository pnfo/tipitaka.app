package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// tests run on the fixture dbs: npm run build:fixture && npm run build:dict:fixture
func fixture(t testing.TB) *Engine {
	t.Helper()
	dir := os.Getenv("TIPITAKA_DB")
	if dir == "" {
		dir = filepath.Join("..", "..", "e2e", "fixtures", "db")
	}
	e, err := Open(dir)
	if err != nil {
		t.Fatalf("open fixture dbs (run npm run build:fixture && npm run build:dict:fixture): %v", err)
	}
	t.Cleanup(e.Close)
	return e
}

var ctx = context.Background()

func TestTree(t *testing.T) {
	e := fixture(t)
	roots, err := e.Children("")
	if err != nil || len(roots) != 4 || roots[0].Key != "mula" {
		t.Fatalf("roots %v %v", roots, err)
	}
	info, err := e.Info("dn-1-1")
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "1. Brahmajālasuttaṃ" || len(info.Path) != 4 || info.Path[3].Key != "dn-1" || info.Next != "dn-1-2" {
		t.Fatalf("info %+v", info)
	}
	if len(info.Commentary) != 1 || info.Commentary[0].Key != "atta-dn-1-1" {
		t.Fatalf("commentary %+v", info.Commentary)
	}
	if _, err := e.Info("nope"); err != ErrNotFound {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestText(t *testing.T) {
	e := fixture(t)
	c, err := e.Text(ctx, "dn-1-1-2", -1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Paras[0].Text != "Cūḷasīlaṃ" || c.Paras[0].Node != "dn-1-1-2" || c.Nodes[0].Key != "dn-1-1-2" {
		t.Fatalf("chunk %+v", c.Paras[0])
	}
	if c.To-c.From != len(c.Paras) {
		t.Fatalf("range %d-%d has %d paras", c.From, c.To, len(c.Paras))
	}
	big, _ := e.Text(ctx, "dn-1", 0, 100000)
	if len(big.Paras) != maxTextCount && len(big.Paras) != big.Book.ParaCount {
		t.Fatalf("count not capped: %d", len(big.Paras))
	}
	if _, err := e.Text(ctx, "dn", -1, 0); err == nil {
		t.Fatal("groups have no text")
	}
}

func TestLinks(t *testing.T) {
	e := fixture(t)
	links, err := e.Links(ctx, "dn-1-1", -1, -1)
	if err != nil {
		t.Fatal(err)
	}
	back := 0
	for _, l := range links {
		if !l.Forward && strings.HasPrefix(l.Key, "atta-dn-1-1") {
			back++
		}
	}
	if back == 0 {
		t.Fatalf("no commentary links into dn-1-1: %v", links)
	}
}

func TestGlosses(t *testing.T) {
	e := fixture(t)
	gs, err := e.Glosses(ctx, "dn-1-1", -1, -1)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := e.Text(ctx, "dn-1-1", -1, 0)
	paras := map[int]string{}
	for _, p := range text.Paras {
		paras[p.Idx] = p.Text
	}
	quoted := 0
	for _, g := range gs {
		if g.Side != "t" || !strings.HasPrefix(g.Key, "atta-dn-1-1") {
			continue
		}
		quoted++
		if p, ok := paras[g.Idx]; ok && g.Idx == g.EIdx && (g.S >= g.E || g.E > len(utf16.Encode([]rune(p)))) {
			t.Fatalf("bad span %+v in %q", g, p)
		}
	}
	if quoted < 20 {
		t.Fatalf("too few aṭṭhakathā glosses on dn-1-1: %d of %d", quoted, len(gs))
	}
	cs, _ := e.Glosses(ctx, "atta-dn-1-1", -1, -1)
	if len(cs) == 0 || cs[0].Side != "c" {
		t.Fatalf("no lemmas in atta-dn-1-1: %v", cs)
	}
}

func TestTitles(t *testing.T) {
	e := fixture(t)
	hits, err := e.Titles(ctx, "brahmajala", nil, 10)
	if err != nil || len(hits) == 0 || hits[0].Key != "dn-1-1" {
		t.Fatalf("titles %v %v", hits, err)
	}
	hits, _ = e.Titles(ctx, "brahmajāla", []string{"atta"}, 10)
	for _, h := range hits {
		if h.Coll != "atta" {
			t.Fatalf("collection filter: %v", h)
		}
	}
	if hits, _ := e.Titles(ctx, "brahmajala", []string{"atta-sp"}, 10); len(hits) == 0 || hits[0].Coll != "atta" {
		t.Fatal("filter by a pitaka group of a collection")
	}
	if hits, _ := e.Titles(ctx, "brahmajala", []string{"vp", "anya"}, 10); len(hits) != 0 {
		t.Fatalf("filter excludes: %v", hits)
	}
	if hits, _ := e.Titles(ctx, "brahmajala", []string{"atta"}, 10); len(hits) == 0 {
		t.Fatal("diacritic insensitive title search")
	}
	// a query with diacritics matching late in a title (an offset past the end of the shorter folded title panicked)
	for _, n := range e.nodes {
		r := []rune(strings.ToLower(n.Title))
		if n.Kind == "group" || len(r) < 4 || !HasDiacritics(n.Title) {
			continue
		}
		q := string(r[len(r)-4:])
		if !HasDiacritics(q) {
			continue
		}
		if hits, err := e.Titles(ctx, q, nil, 5); err != nil || len(hits) == 0 {
			t.Fatalf("titles %q: %v %v", q, hits, err)
		}
	}
}

func TestFts(t *testing.T) {
	e := fixture(t)
	r, err := e.Fts(ctx, FtsQuery{Terms: []string{"bhikkhave"}, Exact: true, Combo: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Combos) != 1 || r.Combos[0].Words[0] != "bhikkhave" || r.Total == 0 || r.Total != r.Combos[0].Freq {
		t.Fatalf("combos %+v total %d", r.Combos, r.Total)
	}
	h := r.Hits[0]
	toks := tokenize(h.Text)
	if h.Offs[0] >= len(toks) || toks[h.Offs[0]] != "bhikkhave" {
		t.Fatalf("hit offset %d does not point to the word in %q (%v)", h.Offs[0], h.Text, toks)
	}
	// prefix (default) finds more forms, diacritic insensitive
	p, _ := e.Fts(ctx, FtsQuery{Terms: []string{"dhamma"}, Combo: -1})
	words := map[string]bool{}
	for _, c := range p.Combos {
		words[c.Words[0]] = true
	}
	if !words["dhammaṃ"] || !words["dhammā"] {
		t.Fatalf("prefix/fold search: %v", words)
	}
	// a final short a is open: dhamma finds dhammo (the Indic scripts' final consonant ධම්ම: the consonant + any vowel)
	if !words["dhammo"] {
		t.Fatalf("open final a: %v", words)
	}
	// not with exact, nor for a long ā
	ex, _ := e.Fts(ctx, FtsQuery{Terms: []string{"dhamma"}, Exact: true, Combo: -1})
	for _, c := range ex.Combos {
		if Fold(c.Words[0]) != "dhamma" {
			t.Fatalf("exact: %v", c.Words)
		}
	}
	// suffix
	s, _ := e.Fts(ctx, FtsQuery{Terms: []string{"*ssa"}, Combo: -1})
	for _, c := range s.Combos {
		if !strings.HasSuffix(Fold(c.Words[0]), "ssa") { // no diacritics typed: tassā matches too
			t.Fatalf("suffix: %v", c.Words)
		}
	}
	if len(s.Combos) == 0 {
		t.Fatal("no suffix matches")
	}
	// phrase
	ph, _ := e.Fts(ctx, FtsQuery{Terms: []string{"evaṃ", "me", "sutaṃ"}, Phrase: true, Exact: true, Combo: -1})
	if ph.Total == 0 {
		t.Fatal("phrase not found")
	}
	for _, h := range ph.Hits {
		if h.Offs[1] != h.Offs[0]+1 || h.Offs[2] != h.Offs[1]+1 {
			t.Fatalf("phrase offsets %v", h.Offs)
		}
	}
	// filter
	f, _ := e.Fts(ctx, FtsQuery{Terms: []string{"bhikkhave"}, Exact: true, Filter: []string{"atta"}, Combo: -1})
	for _, h := range f.Hits {
		if !strings.HasPrefix(h.Key, "atta-") {
			t.Fatalf("filter: %v", h.Key)
		}
	}
	// paging
	pg, _ := e.Fts(ctx, FtsQuery{Terms: []string{"dhamma"}, Combo: -1, Page: 1, PageSize: 5})
	if pg.Total > 5 && len(pg.Hits) == 0 {
		t.Fatal("page 1 empty")
	}
	if _, err := e.Fts(ctx, FtsQuery{Terms: []string{"*"}}); ErrorCode(err) != "bad_request" {
		t.Fatalf("want bad_request, got %v", err)
	}
}

// tokenize is a minimal copy of shared/tokenize.ts for tests (notes skipped, quotes join letters)
func tokenize(text string) []string {
	var out []string
	var cur []rune
	depth := 0
	rs := []rune(text)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '{':
			depth++
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = nil
			}
		case r == '}':
			depth--
		case depth > 0:
		case r == '*':
		case r == '|':
			for i++; i < len(rs) && rs[i] != '|'; i++ {
			}
		case isLetter(r):
			cur = append(cur, r)
		case (r == '’' || r == '‘' || r == '\'') && len(cur) > 0 && i+1 < len(rs):
			j := i
			for j < len(rs) && (rs[j] == '’' || rs[j] == '‘' || rs[j] == '\'') {
				j++
			}
			if j < len(rs) && isLetter(rs[j]) {
				i = j - 1
				continue
			}
			out = append(out, string(cur))
			cur = nil
		default:
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = nil
			}
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	for i := range out {
		out[i] = NormalizeWord(out[i])
	}
	return out
}

func TestDict(t *testing.T) {
	e := fixture(t)
	r, err := e.Dictionary(ctx, "dhamma", nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Entries) == 0 || r.Entries[0].Dist != 0 {
		t.Fatalf("entries %v", r.Entries)
	}
	if len(r.Dpd) == 0 {
		t.Fatal("no dpd headwords for dhamma")
	}
	only, _ := e.Dictionary(ctx, "dhamma", []string{"en-pts"}, 50)
	for _, x := range only.Entries {
		if x.Dict != "en-pts" {
			t.Fatalf("dict filter %v", x.Dict)
		}
	}
	l, err := e.Lookup(ctx, "dhammassa", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Dpd) == 0 || !strings.HasPrefix(l.Dpd[0].Lemma, "dhamma") || len(l.Grammar) == 0 {
		t.Fatalf("lookup %+v", l)
	}
	if l.Dpd[0].Root == nil {
		t.Fatal("root info")
	}
	// DPD not chosen: no DPD headwords or analysis, the other dictionaries still found through its lemmas
	nd, err := e.Lookup(ctx, "dhammassa", []string{"en-pts", "en-ncped"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(nd.Dpd) != 0 || len(nd.Grammar) != 0 || len(nd.Deconstructor) != 0 {
		t.Fatalf("dpd shown without dpd: %+v", nd)
	}
	if len(nd.Entries) == 0 {
		t.Fatal("no dictionary entries through the dpd lemmas")
	}
	for _, x := range nd.Entries {
		if x.Dict != "en-pts" && x.Dict != "en-ncped" {
			t.Fatalf("dict filter %v", x.Dict)
		}
	}
}

func TestQueryJSON(t *testing.T) {
	e := fixture(t)
	var res struct {
		Ok    *NodeInfo `json:"ok"`
		Error string    `json:"error"`
	}
	if err := json.Unmarshal([]byte(e.QueryJSON(`{"op":"node","key":"dn-1-1"}`)), &res); err != nil || res.Ok == nil || res.Ok.Key != "dn-1-1" {
		t.Fatalf("query json %+v %v", res, err)
	}
	if err := json.Unmarshal([]byte(e.QueryJSON(`{"op":"text","key":"dn-1-1","from":5,"count":2}`)), &map[string]any{}); err != nil {
		t.Fatal(err)
	}
	out := e.QueryJSON(`{"op":"nope"}`)
	if !strings.Contains(out, `"not_found"`) {
		t.Fatal(out)
	}
	if out := e.QueryJSON(`not json`); !strings.Contains(out, "bad_request") {
		t.Fatal(out)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{"Dhammā": "dhamma", "ñāṇaṃ": "nanam", "ṭhānaṃ ḍ ḷ ṅ": "thanam d l n"}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q want %q", in, got, want)
		}
	}
	if Levenshtein("dhamma", "dhammā") != 1 || Levenshtein("", "abc") != 3 {
		t.Error("levenshtein")
	}
	for in, want := range map[string]string{"āropa": "ārop", "dhamma": "dhamm", "na": "na", "dhammā": "dhammā", "bhikkhu": "bhikkhu",
		"saṃ": "saṃ", "pīti": "pīti", "ea": "ea", "kāya": "kāy"} {
		if got := openEnd(in); got != want {
			t.Errorf("openEnd(%q) = %q want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"dhamma*": "dhamm*", "*dhamma*": "*dhamm*", "*ssa": "*ssa", "āropa": "āropa", "ka*ta": "ka*ta"} {
		if got := openStarts(in); got != want {
			t.Errorf("openStarts(%q) = %q want %q", in, got, want)
		}
	}
}

func TestLegacyMissing(t *testing.T) {
	e := fixture(t)
	if _, err := e.Legacy(ctx, "zz9", 1); err != ErrNotFound {
		t.Fatalf("legacy %v", err)
	}
}

func TestFtsGroups(t *testing.T) {
	e := fixture(t)
	r, err := e.Fts(ctx, FtsQuery{Terms: []string{"bhikkhave"}, Exact: true, Combo: 0})
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, g := range r.Groups {
		sum += g.Count
		if strings.Contains(g.Key, "dn-1-1-") {
			t.Fatalf("sections must roll up to the sutta: %s %s", g.Key, g.Title)
		}
	}
	if len(r.Groups) == 0 || sum != r.Total {
		t.Fatalf("groups %d sum %d total %d", len(r.Groups), sum, r.Total)
	}
	g := r.Groups[0]
	one, _ := e.Fts(ctx, FtsQuery{Terms: []string{"bhikkhave"}, Exact: true, Combo: 0, Group: g.Key})
	if one.Total != g.Count || len(one.Hits) == 0 || one.Hits[0].Para != g.Para {
		t.Fatalf("group filter: total %d want %d", one.Total, g.Count)
	}
	byFreq, _ := e.Fts(ctx, FtsQuery{Terms: []string{"bhikkhave"}, Exact: true, Combo: 0, SortFreq: true})
	for i := 1; i < len(byFreq.Groups); i++ {
		if byFreq.Groups[i].Count > byFreq.Groups[i-1].Count {
			t.Fatal("sortFreq")
		}
	}
	if _, err := e.Fts(ctx, FtsQuery{Terms: []string{"bhikkhave"}, Combo: 0, Group: "nope"}); ErrorCode(err) != "bad_request" {
		t.Fatal("unknown group")
	}
}

// groups=N lists the first texts only, their number and the matches stay complete; the forms of a word are counted in
// the filtered books
func TestFtsGroupsLimit(t *testing.T) {
	e := fixture(t)
	call := func(p MapParams) *FtsResult {
		t.Helper()
		r, err := e.Call(ctx, "fts", p)
		if err != nil {
			t.Fatal(err)
		}
		return r.(*FtsResult)
	}
	all := call(MapParams{"q": "bhikkhave", "pageSize": "0", "combo": "0"})
	one := call(MapParams{"q": "bhikkhave", "pageSize": "0", "combo": "0", "groups": "1"})
	if len(all.Groups) < 2 || len(one.Groups) != 1 || one.Groups[0].Key != all.Groups[0].Key {
		t.Fatalf("groups %d, with groups=1 %d", len(all.Groups), len(one.Groups))
	}
	if one.GroupsTotal != len(all.Groups) || one.Total != all.Total {
		t.Fatalf("groupsTotal %d of %d, total %d of %d", one.GroupsTotal, len(all.Groups), one.Total, all.Total)
	}
	// every form can be chosen, and has as many hits as its number says
	for _, filter := range []string{"", "atta"} {
		forms := call(MapParams{"q": "dhamma", "pageSize": "0", "filter": filter}).Combos
		for i, c := range forms {
			r := call(MapParams{"q": "dhamma", "pageSize": "0", "filter": filter, "combo": strconv.Itoa(i)})
			sum := 0
			for _, g := range r.Groups {
				sum += g.Count
			}
			if r.Total != c.Freq || sum != c.Freq {
				t.Fatalf("filter %q form %v: freq %d total %d in texts %d", filter, c.Words, c.Freq, r.Total, sum)
			}
			if i > 0 && c.Freq > forms[i-1].Freq {
				t.Fatalf("filter %q: %v is after a rarer form", filter, c.Words)
			}
		}
		if len(forms) < 3 {
			t.Fatalf("filter %q: %d forms", filter, len(forms))
		}
	}
}

func TestFtsNoHits(t *testing.T) {
	e := fixture(t)
	r, err := e.Call(ctx, "fts", MapParams{"q": "bhikkhave", "pageSize": "0"})
	if err != nil {
		t.Fatal(err)
	}
	res := r.(*FtsResult)
	if len(res.Hits) != 0 || len(res.Groups) == 0 || res.Total == 0 {
		t.Fatalf("pageSize=0: hits %d groups %d", len(res.Hits), len(res.Groups))
	}
}

func TestNames(t *testing.T) {
	e := fixture(t)
	// a sutta's nidāna: "ekaṃ samayaṃ bhagavā antarā ca rājagahaṃ antarā ca nāḷandaṃ …"
	u, err := e.Settings(ctx, "dn-1-1", -1)
	if err != nil || u == nil || u.Key != "dn-1-1" || len(u.Rows) != 2 || u.Rows[0].Slug != "rajagaha" || u.Rows[0].Role != "place" || u.Rows[1].Slug != "nalanda" {
		t.Fatalf("dn-1-1 setting %+v %v", u, err)
	}
	// a Dhammapada verse has the setting of its story (Dhp-a: "kattha bhāsitāti? Sāvatthiyaṃ. Kaṃ ārabbhāti? Cakkhupālattheraṃ.")
	u, err = e.Settings(ctx, "kn-dhp-1", 4)
	if err != nil || u == nil || u.Title != "1. Cakkhupālattheravatthu" || u.Para != 4 {
		t.Fatalf("dhp 1 setting %+v %v", u, err)
	}
	roles := map[string]string{}
	for _, r := range u.Rows {
		roles[r.Role] = r.Slug
		if r.Source != "atta" || !strings.HasPrefix(r.EvKey, "atta-kn-dhp") {
			t.Fatalf("dhp row %+v", r)
		}
	}
	if roles["place"] != "savatthi" || roles["about"] != "cakkhupala" {
		t.Fatalf("dhp roles %v", roles)
	}
	// the headings at the top of a page (the reading position when a sutta or vagga is opened): the setting of the
	// text after them
	if u, err := e.Settings(ctx, "kn-dhp-1", 3); err != nil || u == nil || u.Title != "1. Cakkhupālattheravatthu" {
		t.Fatalf("vagga title: the first verse's setting %+v %v", u, err)
	}
	for _, para := range []int{0, 1, 2, 4} { // Namo tassa, Dīghanikāyo, the book, a subhead
		if u, err := e.Settings(ctx, "dn-1", para); err != nil || u == nil || u.Key != "dn-1-1" || u.Rows[0].Slug != "rajagaha" {
			t.Fatalf("dn-1 heading %d: %+v %v", para, u, err)
		}
	}
	if u, err := e.Settings(ctx, "vp-prj-2-1-1", 36); err != nil || u != nil {
		t.Fatalf("a text without a setting: %+v %v", u, err)
	}

	page, err := e.EntityPage(ctx, "savatthi")
	if err != nil || page.Type != "place" || page.Name != "Sāvatthī" || page.Units < 9 {
		t.Fatalf("savatthi %+v %v", page, err)
	}
	if page.Lat == nil || page.Lon == nil || *page.Lat < 27 || *page.Lat > 28 || page.Prec != 1 {
		t.Fatalf("savatthi coordinates %v %v %d", page.Lat, page.Lon, page.Prec)
	}
	if page.Settings[0].Key == "" || page.Settings[0].Coll == "" || page.Settings[0].Book == "" {
		t.Fatalf("setting ref %+v", page.Settings[0])
	}
	if len(page.Related) == 0 || page.Related[0].Slug != "jetavana" || page.Related[0].Role != "place" {
		t.Fatalf("related %+v", page.Related)
	}
	if _, err := e.EntityPage(ctx, "nope"); err != ErrNotFound {
		t.Fatalf("want not found, got %v", err)
	}

	list, err := e.Names(ctx, "sav", nil, 0)
	if err != nil || len(list) != 1 || list[0].Slug != "savatthi" {
		t.Fatalf("names sav %+v %v", list, err)
	}
	list, err = e.Names(ctx, "", []string{"person"}, 0)
	if err != nil || len(list) == 0 {
		t.Fatalf("persons %+v %v", list, err)
	}
	for _, x := range list {
		if x.Type != "person" || (x.Units == 0 && x.Mentions == 0) {
			t.Fatalf("person filter %+v", x)
		}
	}
}

func TestMentions(t *testing.T) {
	e := fixture(t)
	// DN 1: "… Suppiyopi kho paribbājako … saddhiṃ antevāsinā brahmadattena māṇavena"
	ns, err := e.ParaNames(ctx, "dn-1-1-1", 5, 6)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := e.Text(ctx, "dn-1-1-1", 5, 1)
	text := utf16.Encode([]rune(c.Paras[0].Text))
	found := map[string]bool{}
	for _, n := range ns {
		w := string(utf16.Decode(text[n.S:n.E]))
		if n.Idx != 5 || !strings.Contains(strings.ToLower(w), strings.ToLower(n.Name[:3])) {
			t.Fatalf("mention %s at %d:%d is %q", n.Slug, n.S, n.E, w)
		}
		found[n.Slug] = true
	}
	for _, s := range []string{"rajagaha", "nalanda", "suppiya-1", "brahmadatta-5"} {
		if !found[s] {
			t.Fatalf("no mention of %s in %v", s, found)
		}
	}

	page, err := e.EntityPage(ctx, "suppiya-1")
	if err != nil || page.Mentions == 0 || len(page.Books) == 0 || page.Books[0].Sure == 0 {
		t.Fatalf("suppiya page %+v %v", page, err)
	}
	co := false
	for _, r := range page.Comentions {
		co = co || r.Slug == "brahmadatta-5"
	}
	if !co {
		t.Fatalf("comentions %+v", page.Comentions)
	}
	ms, err := e.Mentions(ctx, "suppiya-1", page.Books[0].Book, false, 0)
	if err != nil || len(ms) == 0 || !strings.Contains(strings.ToLower(ms[0].Word), "suppiy") || ms[0].Key == "" {
		t.Fatalf("mentions %+v %v", ms, err)
	}
	list, err := e.Names(ctx, "", []string{"person"}, 0)
	if err != nil || len(list) == 0 || list[0].Mentions == 0 {
		t.Fatalf("names %+v %v", list, err)
	}
}

// Chunks (what the reader loads at a time) are an amount of text: reading a book on from its start, or back from its
// end, gives every paragraph once, and no chunk is more than the budget and its last paragraph.
func TestTextChunks(t *testing.T) {
	e := fixture(t)
	size := func(ps []Para) (n int) {
		for _, p := range ps {
			n += utf8.RuneCountInString(p.Text)
		}
		return
	}
	// back: the chunk was read backwards; whole: it has all that was asked for (the rest of the book or of the text)
	check := func(b Book, c *TextChunk, back, whole bool) {
		t.Helper()
		if len(c.Paras) != c.To-c.From || len(c.Paras) == 0 || c.Paras[0].Idx != c.From || c.Paras[len(c.Paras)-1].Idx != c.To-1 {
			t.Fatalf("%s [%d, %d): %d paragraphs", b.Name, c.From, c.To, len(c.Paras))
		}
		if len(c.Paras) > maxChunkParas {
			t.Fatalf("%s [%d, %d): more than %d paragraphs", b.Name, c.From, c.To, maxChunkParas)
		}
		// it ends with the paragraph that reaches the budget: without that one it is below it ...
		before := c.Paras[:len(c.Paras)-1]
		if back {
			before = c.Paras[1:]
		}
		if size(before) >= textBudget {
			t.Fatalf("%s [%d, %d): %d characters before its last paragraph, more than a chunk", b.Name, c.From, c.To, size(before))
		}
		// ... and it is not cut short
		if !whole && size(c.Paras) < textBudget && len(c.Paras) < maxChunkParas {
			t.Fatalf("%s [%d, %d): only %d characters in %d paragraphs", b.Name, c.From, c.To, size(c.Paras), len(c.Paras))
		}
	}
	chunks, biggest := 0, 0
	for _, b := range e.books {
		at := 0
		for at < b.ParaCount { // reading on
			c, err := e.TextNext(ctx, b.RootKey, at)
			if err != nil || c.From != at {
				t.Fatalf("%s next from %d: %v, %v", b.Name, at, c, err)
			}
			check(b, c, false, c.To == b.ParaCount)
			at = c.To
			chunks++
			biggest = max(biggest, size(c.Paras))
		}
		at = b.ParaCount
		for at > 0 { // reading back
			c, err := e.TextPrev(ctx, b.RootKey, at)
			if err != nil || c.To != at {
				t.Fatalf("%s before %d: %v, %v", b.Name, at, c, err)
			}
			check(b, c, true, c.From == 0)
			at = c.From
		}
	}
	t.Logf("%d books in %d chunks, the biggest %d characters", len(e.books), chunks, biggest)
	// the first chunk of a text ends with the text; a call for a number of paragraphs gets that many
	for _, n := range e.nodes {
		if n.Book < 0 {
			continue
		}
		c, err := e.Text(ctx, n.Key, -1, 0)
		if err != nil || c.From != n.Start || c.To > n.End {
			t.Fatalf("%s: %v, %v", n.Key, c, err)
		}
		check(e.books[n.Book], c, false, c.To == n.End)
	}
	if c, _ := e.Text(ctx, "dn-1", 0, 300); len(c.Paras) != min(300, c.Book.ParaCount) {
		t.Errorf("300 paragraphs asked for, %d", len(c.Paras))
	}
	if _, err := e.Call(ctx, "text", MapParams{"key": "dn-1", "from": "0", "chunk": "sideways"}); ErrorCode(err) != "bad_request" {
		t.Errorf("chunk=sideways: %v", err)
	}
}
