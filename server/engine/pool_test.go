package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"testing"
	"time"
)

// A call must not ask for a second database connection while it holds one (open rows): when every connection of the
// pool is held by such calls none of them gets its second one, and nothing moves until they time out. On tipitaka.app
// that was Links and Settings looking up a node per row (2026-12-17: every render slot taken for 20 s with an idle
// CPU, whenever 8 text tabs loaded at the same moment).
//
// Measured here, not read off the code: with one connection per database such a call can not finish. Every op of Ops
// is called for every key / name of the database (the fixture; TIPITAKA_DB=../../db for the whole corpus).
// (Waits alone are fine: fts reads its terms side by side, each on one connection, and they take turns.)
func TestOneConnection(t *testing.T) {
	e := fixture(t)
	samples := opSamples(t, e)
	for _, op := range Ops {
		if _, ok := samples[op]; !ok {
			t.Errorf("op %s has no sample calls: add them to opSamples", op)
		}
	}
	e.text.SetMaxOpenConns(1)
	if e.dict != nil {
		e.dict.SetMaxOpenConns(1)
	}
	for _, op := range Ops {
		calls := samples[op]
		start, answers, waits := time.Now(), 0, e.text.Stats().WaitCount
		for _, p := range calls {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			res, err := e.Call(c, op, p)
			stuck := c.Err() != nil
			cancel()
			if stuck {
				t.Errorf("%s %v needs more than one connection at a time (no answer with one: %v)", op, p, err)
				break // the next ones would wait as long
			}
			if err == nil && res != nil {
				answers++
			}
		}
		if answers == 0 {
			t.Errorf("%s: none of the %d sample calls gave an answer, nothing was measured", op, len(calls))
		}
		t.Logf("%-9s %6d calls, %6d answers, %4d waits for a connection, %v", op, len(calls), answers, e.text.Stats().WaitCount-waits, time.Since(start).Round(time.Millisecond))
	}
	// the calls of the server that are not ops
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := e.NameSlugs(c); err != nil && e.hasNames {
		t.Errorf("NameSlugs: %v", err)
	}
}

// The same under load: many calls of every op at once on the pool as it is opened. Each must come back.
func TestConcurrentCalls(t *testing.T) {
	e := fixture(t)
	samples := opSamples(t, e)
	const each = 40 // more than the connections of a pool
	type result struct {
		op  string
		err error
	}
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out := make(chan result)
	n := 0
	for _, op := range Ops {
		calls := samples[op]
		if len(calls) == 0 {
			continue
		}
		for i := 0; i < each; i++ {
			n++
			go func(op string, p MapParams) {
				_, err := e.Call(c, op, p)
				out <- result{op, err}
			}(op, calls[i%len(calls)])
		}
	}
	stuck := map[string]int{}
	for i := 0; i < n; i++ {
		if r := <-out; errors.Is(r.err, context.DeadlineExceeded) || errors.Is(r.err, context.Canceled) {
			stuck[r.op]++ // (Call gives up by itself after callTimeout)
		}
	}
	if len(stuck) > 0 {
		t.Errorf("calls that timed out when %d ran at once: %v", n, stuck)
	}
}

// opSamples: calls of every op that reach its queries, made from what the database holds: every text key (as a whole
// and as a window of paragraphs), every name, the words of the node titles.
func opSamples(t testing.TB, e *Engine) map[string][]MapParams {
	t.Helper()
	ctx := context.Background()
	lang := "" // an interface language the names are translated to: the ops of names read it (names_tr.go)
	if e.nameTr != nil {
		_ = e.text.QueryRowContext(ctx, "SELECT lang FROM entity_tr LIMIT 1").Scan(&lang)
	}
	withLang := func(p MapParams) MapParams {
		if lang != "" {
			p["lang"] = lang
		}
		return p
	}
	s := map[string][]MapParams{"meta": {{}}, "dicts": {{}}, "children": {{"key": ""}}}
	words := map[string]bool{}
	for _, n := range e.nodes {
		s["children"] = append(s["children"], MapParams{"key": n.Key})
		s["node"] = append(s["node"], MapParams{"key": n.Key})
		for _, w := range splitWords(n.fold) {
			words[w] = true
		}
		if n.Book < 0 {
			continue
		}
		mid := strconv.Itoa((n.Start + n.End) / 2)
		s["text"] = append(s["text"], MapParams{"key": n.Key}, MapParams{"key": n.Key, "from": mid, "count": "50"},
			MapParams{"key": n.Key, "from": mid, "chunk": "next"}, MapParams{"key": n.Key, "from": mid, "chunk": "prev"})
		for _, op := range []string{"links", "glosses", "paranames"} {
			s[op] = append(s[op], withLang(MapParams{"key": n.Key}), withLang(MapParams{"key": n.Key, "from": strconv.Itoa(n.Start), "to": strconv.Itoa(n.End)}))
		}
		s["settings"] = append(s["settings"], withLang(MapParams{"key": n.Key}), withLang(MapParams{"key": n.Key, "para": mid}))
	}
	list := make([]string, 0, len(words))
	for w := range words {
		list = append(list, w)
	}
	sort.Strings(list)
	if max := 3000; len(list) > max { // every n-th word of the whole corpus
		step := len(list) / max
		var some []string
		for i := 0; i < len(list); i += step {
			some = append(some, list[i])
		}
		list = some
	}
	for i, w := range list {
		s["titles"] = append(s["titles"], MapParams{"q": w})
		s["dict"] = append(s["dict"], MapParams{"w": w})
		s["lookup"] = append(s["lookup"], MapParams{"w": w})
		if i%20 == 0 { // searches of one word, of two near each other, of a phrase, by prefix; hits listed and grouped
			next := list[(i+1)%len(list)]
			s["fts"] = append(s["fts"], MapParams{"q": w}, MapParams{"q": w, "exact": "1", "pageSize": "0"}, MapParams{"q": w + " " + next},
				MapParams{"q": w + " " + next, "phrase": "1"}, MapParams{"q": w[:1] + "*", "combo": "0", "sortFreq": "1"})
		}
	}
	if e.hasNames {
		slugs, err := e.NameSlugs(ctx)
		if err != nil {
			t.Fatal(err)
		}
		s["names"] = append(s["names"], withLang(MapParams{"q": ""}))
		for _, slug := range slugs {
			s["entity"] = append(s["entity"], withLang(MapParams{"slug": slug}))
			page, err := e.EntityPage(ctx, slug)
			if err != nil {
				t.Fatal(err)
			}
			for i, b := range page.Books { // its mentions in the first and the last book that has some
				if i == 0 || i == len(page.Books)-1 {
					s["mentions"] = append(s["mentions"], MapParams{"slug": slug, "book": strconv.Itoa(b.Book)}, MapParams{"slug": slug, "book": strconv.Itoa(b.Book), "maybe": "1"})
				}
			}
			s["names"] = append(s["names"], withLang(MapParams{"q": slug[:min(3, len(slug))]}))
		}
	}
	rows, err := e.text.QueryContext(ctx, "SELECT file, line FROM legacy")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var file string
		var line int
		if err := rows.Scan(&file, &line); err != nil {
			t.Fatal(err)
		}
		s["legacy"] = append(s["legacy"], MapParams{"file": file, "line": fmt.Sprint(line)})
	}
	return s
}

func splitWords(s string) []string {
	var out []string
	word := []rune{}
	flush := func() {
		if len(word) > 1 {
			out = append(out, string(word))
		}
		word = word[:0]
	}
	for _, r := range s {
		if r == ' ' || r == '-' || r == '.' || r == ',' || r == '(' || r == ')' || (r >= '0' && r <= '9') {
			flush()
		} else {
			word = append(word, r)
		}
	}
	flush()
	return out
}
