package engine

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Searches that would end on "no results" (a quarter of the searches of tipitaka.app, Oct - Dec 2026): a full text
// search is relaxed step by step (ftsRelax), the dictionary analyses inflected words as a tap in a text does
// (DictSearch), titles are tried in other spellings (titleSpellings), and what is still not found gets suggestions one
// letter away (suggest). No tables of their own: the dbs of the installed apps serve too.

const (
	maxTerms     = 8
	relaxTimeout = 1500 * time.Millisecond // of the relaxed steps together: the plain search was already answered
	minSuggest   = 4                       // letters of a word that gets suggestions (shorter ones are near everything)
	maxSuggest   = 5
)

// cleanQuery keeps the words and wildcards of a query as the index has them (shared/tokenize.ts): punctuation and digits
// separate words, quotes inside a word and invisible characters go.
func cleanQuery(q string) string {
	rs := []rune(q)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case isLetter(r) || strings.ContainsRune("*?%_", r):
			b.WriteRune(r)
		case unicode.Is(unicode.Cf, r):
		case strings.ContainsRune("‘’'`", r) && i > 0 && i+1 < len(rs) && joinsWord(rs[i-1]) && joinsWord(rs[i+1]):
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func joinsWord(r rune) bool { return isLetter(r) || strings.ContainsRune("‘’'`", r) }

// ftsRelax finds the first wider reading of a query without results that has some: without diacritics, then the words
// of a phrase near each other. relaxed names the steps taken (nil base: nothing found).
func (e *Engine) ftsRelax(ctx context.Context, q FtsQuery) (*ftsBase, []string, error) {
	rctx, cancel := context.WithTimeout(ctx, relaxTimeout)
	defer cancel()
	folded := make([]string, len(q.Terms))
	marks := false
	for i, t := range q.Terms {
		folded[i] = Fold(t)
		marks = marks || HasDiacritics(t)
	}
	type step struct {
		terms []string
		near  bool
		names []string
	}
	var steps []step
	if marks {
		steps = append(steps, step{folded, false, []string{"marks"}})
	}
	if q.Phrase && len(q.Terms) > 1 && !fragments(q.Terms) {
		steps = append(steps, step{q.Terms, true, []string{"near"}})
		if marks {
			steps = append(steps, step{folded, true, []string{"marks", "near"}})
		}
	}
	for _, s := range steps {
		r := q
		r.Terms = s.terms
		if s.near {
			r.Phrase, r.Order = false, false
		}
		base, err := e.ftsBaseOf(rctx, r)
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if rctx.Err() != nil {
			return nil, nil, nil // out of time: no results, as without relaxing
		}
		if err != nil { // too broad: the next step
			continue
		}
		if len(base.combos) > 0 {
			return base, s.names, nil
		}
	}
	return nil, nil, nil
}

// fragments: mostly parts of one or two letters (a phrase typed syllable by syllable). Near each other they are
// everywhere, and take seconds to find.
func fragments(terms []string) bool {
	short := 0
	for _, t := range terms {
		if len([]rune(strings.Trim(t, "*?%_"))) < 3 {
			short++
		}
	}
	return 2*short > len(terms)
}

// ftsSuggest: queries one letter away from one that found nothing. Several words: the words that are in no text are
// replaced, if that finds something.
func (e *Engine) ftsSuggest(ctx context.Context, q FtsQuery) ([]string, error) {
	if len(q.Terms) == 1 {
		return e.suggest(ctx, q.Terms[0], false)
	}
	fixed := append([]string(nil), q.Terms...)
	changed := false
	for i, t := range q.Terms {
		toks, _, err := e.matchTokens(ctx, t, q.Exact)
		if err != nil {
			return nil, err
		}
		if len(toks) > 0 {
			continue
		}
		s, err := e.suggest(ctx, t, false)
		if err != nil || len(s) == 0 {
			return nil, err
		}
		fixed[i], changed = s[0], true
	}
	if !changed {
		return nil, nil
	}
	r := q
	r.Terms = fixed
	if base, err := e.ftsBaseOf(ctx, r); err == nil && len(base.combos) > 0 {
		return []string{strings.Join(fixed, " ")}, nil
	}
	if base, _, err := e.ftsRelax(ctx, r); err != nil || base == nil {
		return nil, err
	}
	return []string{strings.Join(fixed, " ")}, nil
}

// editsOf: the words one letter away from a folded word (a letter added, left out, changed, or two swapped) with a
// weight: the letters mostly mistaken in Pāḷi - a double consonant or an h - count more.
func editsOf(w string) map[string]float64 {
	const letters = "abcdeghijklmnoprstuvy"
	r := []rune(w)
	out := map[string]float64{}
	add := func(x []rune, weight float64) {
		if s := string(x); s != w && weight > out[s] {
			out[s] = weight
		}
	}
	join := func(parts ...[]rune) []rune {
		var x []rune
		for _, p := range parts {
			x = append(x, p...)
		}
		return x
	}
	// a letter that is often one too many or too few at i of x
	often := func(x []rune, i int) float64 {
		if x[i] == 'h' || (i > 0 && x[i-1] == x[i]) || (i+1 < len(x) && x[i+1] == x[i]) {
			return 4
		}
		return 1
	}
	for i := 0; i <= len(r); i++ {
		if i < len(r) {
			add(join(r[:i], r[i+1:]), often(r, i))
		}
		if i+1 < len(r) {
			add(join(r[:i], []rune{r[i+1], r[i]}, r[i+2:]), 1)
		}
		for _, c := range letters {
			x := join(r[:i], []rune{c}, r[i:])
			add(x, often(x, i))
			if i < len(r) {
				add(join(r[:i], []rune{c}, r[i+1:]), 1)
			}
		}
	}
	return out
}

// suggest finds words of the texts (inDict: that the dictionaries know) one letter away from a word, the likeliest
// first: how the letters differ and how often the word occurs.
func (e *Engine) suggest(ctx context.Context, word string, inDict bool) ([]string, error) {
	f := Fold(NormalizeWord(word))
	if len([]rune(f)) < minSuggest || strings.ContainsAny(f, "*?%_ ") {
		return nil, nil
	}
	edits := editsOf(f)
	folds := make([]any, 0, len(edits))
	for x := range edits {
		folds = append(folds, x)
	}
	type cand struct {
		w     string
		score float64
	}
	best := map[string]cand{} // by fold: the commonest spelling
	forms := map[string]cand{}
	if err := inChunks(folds, func(part []any) error {
		rows, err := e.text.QueryContext(ctx, "SELECT w, fold, freq FROM token WHERE fold IN ("+placeholders(len(part))+")", part...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var w, fold string
			var freq int
			if err := rows.Scan(&w, &fold, &freq); err != nil {
				return err
			}
			forms[w] = cand{w, edits[fold] * math.Sqrt(float64(freq))}
		}
		return rows.Err()
	}); err != nil {
		return nil, err
	}
	if inDict {
		known := map[string]bool{} // words (dpd_lookup) and folds (headwords)
		words := make([]any, 0, len(forms))
		for w := range forms {
			words = append(words, w)
		}
		collect := func(sql string, args []any, fn func(fold, w string)) error {
			return inChunks(args, func(part []any) error {
				rows, err := e.dict.QueryContext(ctx, strings.Replace(sql, "(?)", "("+placeholders(len(part))+")", 1), part...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var fold, w string
					if err := rows.Scan(&fold, &w); err != nil {
						return err
					}
					fn(fold, w)
				}
				return rows.Err()
			})
		}
		if err := collect("SELECT word, word FROM dpd_lookup WHERE word IN (?)", words, func(_, w string) { known[w] = true }); err != nil {
			return nil, err
		}
		heads, inDicts := map[string]cand{}, map[string]int{}
		if err := collect("SELECT e.fold, e.word FROM entry e JOIN dict d ON d.id = e.dict_id WHERE d.opt_in = 0 AND e.fold IN (?)", folds,
			func(fold, w string) { w = NormalizeWord(w); heads[w] = cand{w, edits[fold]}; inDicts[w]++ }); err != nil {
			return nil, err
		}
		// a headword is what a dictionary is asked for: it stands for the words that fold the same (dhamma, not dhammā; the
		// spelling most dictionaries have)
		// and comes before forms of about the same frequency
		headOf := map[string]string{}
		for w := range heads {
			if f := Fold(w); headOf[f] == "" || inDicts[w] > inDicts[headOf[f]] || (inDicts[w] == inDicts[headOf[f]] && w < headOf[f]) {
				headOf[f] = w
			}
		}
		top := map[string]float64{}
		for w, c := range forms {
			f := Fold(w)
			top[f] = max(top[f], c.score)
			if headOf[f] != "" || !known[w] {
				delete(forms, w)
			}
		}
		for f, w := range headOf {
			forms[w] = cand{w, 2 * max(heads[w].score, top[f])}
		}
	}
	for _, c := range forms {
		fold := Fold(c.w)
		if b, ok := best[fold]; !ok || c.score > b.score || (c.score == b.score && c.w < b.w) {
			best[fold] = c
		}
	}
	list := make([]cand, 0, len(best))
	for _, c := range best {
		list = append(list, c)
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].score != list[b].score {
			return list[a].score > list[b].score
		}
		return list[a].w < list[b].w
	})
	var out []string
	for i := 0; i < len(list) && i < maxSuggest; i++ {
		out = append(out, list[i].w)
	}
	return out, nil
}

func inChunks(args []any, fn func(part []any) error) error {
	const chunk = 500
	for s := 0; s < len(args); s += chunk {
		if err := fn(args[s:min(s+chunk, len(args))]); err != nil {
			return err
		}
	}
	return nil
}

func (r *DictResult) empty() bool {
	return len(r.Entries) == 0 && len(r.Dpd) == 0 && len(r.Breakups) == 0 && len(r.Grammar) == 0 && len(r.Deconstructor) == 0
}

// DictSearch looks up a typed word (op dict): Dictionary, and for a word that is no headword its analysis, as a tap on
// it in a text gives (Lookup: dhammassa -> dhamma), before the words that begin with it.
func (e *Engine) DictSearch(ctx context.Context, word string, dicts []string, limit int) (*DictResult, error) {
	if c := cleanQuery(word); c != "" {
		word = c
	}
	res, err := e.dictForms(ctx, word, dicts, limit)
	if err != nil || !res.empty() || strings.ContainsAny(res.Word, "*?") || res.Word == "" {
		return res, err
	}
	if strings.Contains(word, " ") { // a compound written apart (indriya saṃvara)
		joined, err := e.dictForms(ctx, strings.ReplaceAll(word, " ", ""), dicts, limit)
		if err != nil {
			return nil, err
		}
		if !joined.empty() {
			return joined, nil
		}
		return res, nil
	}
	res.Suggest, err = e.suggest(ctx, word, true)
	return res, err
}

func (e *Engine) dictForms(ctx context.Context, word string, dicts []string, limit int) (*DictResult, error) {
	res, err := e.Dictionary(ctx, word, dicts, limit)
	if err != nil || res.Word == "" || strings.ContainsAny(res.Word, "*?") {
		return res, err
	}
	exact := false // (some dictionaries have inflected forms as headwords: DPD analyses those too)
	for _, x := range res.Entries {
		exact = exact || x.Dist == 0
	}
	if exact && !hasDpd(dicts) {
		return res, nil
	}
	f := Fold(res.Word)
	for _, h := range res.Dpd {
		if w := strings.Fields(h.Lemma); len(w) > 0 && Fold(w[0]) == f {
			return res, nil
		}
	}
	l, err := e.Lookup(ctx, word, dicts, 50)
	if err != nil {
		return nil, err
	}
	if len(l.Entries) == 0 && len(l.Dpd) == 0 && len(l.Grammar) == 0 && len(l.Deconstructor) == 0 {
		return res, nil
	}
	l.Inflected = !exact
	seen, heads := map[int64]bool{}, map[int]bool{}
	for _, x := range l.Entries {
		seen[x.id] = true
	}
	for _, h := range l.Dpd {
		heads[h.ID] = true
	}
	for _, x := range res.Entries {
		if !seen[x.id] {
			l.Entries = append(l.Entries, x)
		}
	}
	for _, h := range res.Dpd {
		if !heads[h.ID] {
			l.Dpd = append(l.Dpd, h)
		}
	}
	return l, nil
}

var sutraRe = regexp.MustCompile(`s[uū]tra(ya|ṃ)?(\s|$)`)

// titleSpellings: other spellings of a title query that found nothing, the closest first: without punctuation, sutta for
// sūtra (as in Sinhala, Hindi and Thai), without diacritics.
func titleSpellings(q string) []string {
	c := cleanQuery(q)
	s := strings.TrimSpace(sutraRe.ReplaceAllString(c, "sutta$2"))
	var out []string
	seen := map[string]bool{q: true, "": true}
	for _, x := range []string{c, s, Fold(s)} {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
