package main

// /mcp: the texts, the commentaries and the dictionaries for AI agents (Model Context Protocol, streamable HTTP).
// Read-only, no login, stateless: every POST is a whole request, nothing is kept between two. Built on the official
// Go SDK, which speaks the current and the older protocol versions.
//
// `search` and `fetch` have the names and the result shapes ChatGPT asks for (results: id, title, url; document: id,
// title, text, url, metadata); the others are for agents that take any tool. An id is a key of the site, with
// #p<paragraph> for a place in it - the same as in the url. dev-docs/mcp.md

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"tipitaka.app/server/convert"
	"tipitaka.app/server/engine"
)

const (
	mcpSlots      = 2 // tools running at once: agents ask in bursts, the visitors of the site have their own slots
	mcpWait       = 8 * time.Second
	mcpTimeout    = 15 * time.Second
	mcpBody       = 64 << 10
	mcpResults    = 10    // texts of a search page
	mcpMaxResults = 25    //
	mcpExplain    = 1500  // characters of one explanation
	mcpBudget     = 12000 // characters of an answer of the commentary tool
	mcpEntry      = 2000  // characters of one dictionary entry
)

const mcpInstructions = `Tipitaka.app: the complete Pāli Tipiṭaka of the Chaṭṭha Saṅgāyana (CST) edition with its commentaries (Aṭṭhakathā), sub-commentaries (Ṭīkā) and later works, and Pāli dictionaries.

- The texts are in Pāli only; there are no translations. Search with Pāli words (any script, diacritics optional): for "mindfulness of breathing" search "ānāpānassati". When you translate, say that the translation is yours.
- An id is a place in the texts: "mn-1-1-10" is a sutta, "mn-1-1-10#p1056" a paragraph in it. fetch, commentary and contents take ids, urls of tipitaka.app, and references such as "MN 10", "SN 56.11", "AN 4.77", "Dhp 183".
- Collections: mula (the Tipiṭaka itself), atta (Aṭṭhakathā), tika (Ṭīkā), anya (other works, such as the Visuddhimagga). Say which one a quotation is from: a commentary is not the Buddha's word.
- Quote only what fetch or commentary returned, and link the url of the paragraph. Search results are only snippets.
- To explain a passage, fetch it, then call commentary with the same id: it returns what the commentaries say about its words.`

func (a *App) newMCP() http.Handler {
	s := mcp.NewServer(&mcp.Implementation{Name: "tipitaka-app", Title: "Tipiṭaka.app", Version: "1.0.0", WebsiteURL: a.cfg.Site},
		&mcp.ServerOptions{Instructions: mcpInstructions, Capabilities: &mcp.ServerCapabilities{}})
	addTool(a, s, "search", "Search the Pāli texts",
		"Find passages of the Pāli Tipiṭaka and its commentaries by their words, and suttas or books by their title or reference (\"MN 10\"). "+
			"The query must be in Pāli, not English. A word also finds its other endings (dhamma: dhammo, dhammaṃ ...); * stands for any letters (*vipassanā). "+
			"Several words are searched as a phrase, and when that finds nothing, near each other. "+
			"The answer also says what lies outside the search (other collections, forms left out by exact, the words of a rare phrase): use it to widen or correct the query. "+
			"Returns matching titles first, then the texts with the most hits, each with a snippet around one hit; use fetch to read them.", a.mcpSearch)
	addTool(a, s, "fetch", "Read a text",
		"Read a sutta, chapter or passage in Pāli (about 10,000 characters at a time) by its id, tipitaka.app url or reference (\"MN 10\", \"Dhp 183\"). "+
			"Every paragraph begins with its number in brackets, [56]: its id is <id>#p56 and its url ends in #p56. [PTS 1.55] marks where a page of the Pali Text Society edition begins (volume.page). "+
			"metadata.next is the id to read on with, metadata.commentary are the texts that comment on this one.", a.mcpFetch)
	addTool(a, s, "commentary", "Commentary on a passage",
		"What the traditional commentaries say about the words of a passage: each quoted word or phrase with its explanation in Pāli from the Aṭṭhakathā (or the Ṭīkā, for an Aṭṭhakathā passage). "+
			"Give the id of a paragraph (mn-1-1-10#p1056) for that paragraph and those after it, or of a whole sutta.", a.mcpCommentary)
	addTool(a, s, "dictionary", "Pāli dictionary",
		"Look up a Pāli word, also an inflected form or a compound as it stands in a text: its grammar, its parts, the Digital Pāḷi Dictionary in English, "+
			"and entries of other dictionaries (PTS, Critical Pāli Dictionary, Proper Names; also Sinhala, Thai, Myanmar, Hindi and others).", a.mcpDictionary)
	addTool(a, s, "contents", "Contents of a collection or book",
		"The table of contents: the collections without an id, or the parts of a collection, nikāya, book or chapter.", a.mcpContents)

	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true,
		MaxRequestBodyBytes: mcpBody, PropagateRequestCancellation: true,
		// nginx asks on 127.0.0.1 for tipitaka.app; there is nothing here that a rebound name could reach but public texts
		DisableLocalhostProtection: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// agents that run in a browser
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id, Mcp-Protocol-Version")
		w.Header().Set("Cache-Control", "no-store")
		switch {
		case r.Method == http.MethodOptions:
			w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
			if h := r.Header.Get("Access-Control-Request-Headers"); h != "" {
				w.Header().Set("Access-Control-Allow-Headers", h)
			}
			w.Header().Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && !strings.Contains(r.Header.Get("Accept"), "text/event-stream"): // a person opened it
			http.Redirect(w, r, "/latn/help#agents", http.StatusFound)
		default:
			h.ServeHTTP(w, r)
		}
	})
}

// addTool: a read-only tool with a slot, a time limit and a count in the statistics. A panic is an error of the call:
// the SDK runs tools in goroutines of its own, out of reach of recoverMiddleware.
func addTool[In, Out any](a *App, s *mcp.Server, name, title, desc string, f func(context.Context, In) (Out, error)) {
	no := false
	mcp.AddTool(s, &mcp.Tool{Name: name, Title: title, Description: desc,
		Annotations: &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: &no, OpenWorldHint: &no}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (_ *mcp.CallToolResult, out Out, err error) {
			defer func() {
				if p := recover(); p != nil {
					log.Printf("panic in mcp %s: %v\n%s", name, p, debug.Stack())
					err = errors.New("internal error")
				}
			}()
			a.stats.add("mcp", name, "", 1)
			if !a.guard.mcp.acquire(ctx, mcpWait) {
				a.guard.stats.apiBusy.Add(1)
				return nil, out, errors.New("the server is busy, please try again in a few seconds")
			}
			defer a.guard.mcp.release()
			ctx, cancel := context.WithTimeout(ctx, mcpTimeout)
			defer cancel()
			if out, err = f(ctx, in); err != nil {
				switch engine.ErrorCode(err) {
				case "timeout":
					err = errors.New("this took too long: use longer or more specific words, or search in one collection or book (in)")
				case "internal":
					var me mcpError
					if !errors.As(err, &me) {
						log.Printf("mcp %s: %v", name, err)
						err = errors.New("internal error")
					}
				}
			}
			return nil, out, err
		})
}

// mcpError is a message for the agent.
type mcpError string

func (e mcpError) Error() string { return string(e) }

// ---------------- places ----------------

type place struct {
	n      *engine.NodeInfo
	para   int // -1: the start of the node
	approx bool
}

func placeID(key string, para int) string {
	if para < 0 {
		return key
	}
	return key + "#p" + strconv.Itoa(para)
}

func (a *App) placeURL(key string, para int) string {
	return a.cfg.Site + "/latn/" + placeID(key, para)
}

// resolve reads an id (key, key#p56), a url of the site or a reference (MN 10).
func (a *App) resolve(ctx context.Context, id string) (*place, error) {
	id = strings.TrimSpace(id)
	key, para := id, -1
	if u, err := url.Parse(id); err == nil && u.Host != "" {
		key = strings.Trim(u.Path, "/")
		key = key[strings.LastIndex(key, "/")+1:]
		if u.Fragment != "" {
			key += "#" + u.Fragment
		}
	}
	if k, frag, ok := strings.Cut(key, "#"); ok {
		key = k
		if n, err := strconv.Atoi(strings.TrimPrefix(frag, "p")); err == nil && n >= 0 {
			para = n
		}
	}
	key = strings.ToLower(strings.TrimSpace(key))
	approx := false
	if !a.eng.HasKey(key) {
		ref, err := a.eng.ResolveRef(ctx, id)
		if errors.Is(err, engine.ErrNotFound) {
			return nil, mcpError(fmt.Sprintf("there is no text %q. Ids come from search and contents (mn-1-1-10, mn-1-1-10#p1056); references are written MN 10, SN 56.11, AN 4.77, Dhp 183", id))
		} else if err != nil {
			return nil, err
		}
		key, para, approx = ref.Key, ref.Para, ref.Approx
	}
	n, err := a.eng.Info(key)
	if err != nil {
		return nil, err
	}
	if para >= 0 && n.Book >= 0 && (para < n.Start || para >= n.End) { // the paragraph decides
		at, err := a.eng.NodeAt(ctx, n.Book, para)
		if err != nil {
			return nil, mcpError(fmt.Sprintf("%s has no paragraph %d: it has the paragraphs %d to %d", key, para, n.Start, n.End-1))
		}
		if n, err = a.eng.Info(at.Key); err != nil {
			return nil, err
		}
	}
	return &place{n, para, approx}, nil
}

func pathOf(n *engine.NodeInfo) string {
	t := make([]string, 0, len(n.Path))
	for _, p := range n.Path {
		t = append(t, p.Title)
	}
	return strings.Join(t, " › ")
}

const approxNote = "Numbers of suttas and verses differ by a few between editions: this is the one counted in this edition (CST). Check that it is the text you mean, else one of its neighbours."

// ---------------- text ----------------

var (
	pageRef = regexp.MustCompile(`\|([MVPT])(\d+)\.(\d+)\|`)
	noteRe  = regexp.MustCompile(`\{[^{}]*\}`)
	spaces  = regexp.MustCompile(`[ \t]{2,}`)
)

// readable: the stored markup without the notes (variant readings) and the pages of other editions; pages: with
// those of the PTS edition
func readable(s string, pages bool) string {
	s = noteRe.ReplaceAllString(s, "")
	s = pageRef.ReplaceAllStringFunc(s, func(m string) string {
		p := pageRef.FindStringSubmatch(m)
		if p[1] != "P" || !pages {
			return ""
		}
		page, _ := strconv.Atoi(p[3])
		return fmt.Sprintf("[PTS %s.%d]", p[2], page)
	})
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}

func cut(s string, n int) (string, bool) {
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	r := []rune(s)[:n]
	for i := n - 1; i > n*3/4; i-- { // at the end of a word
		if r[i] == ' ' || r[i] == '\n' {
			r = r[:i]
			break
		}
	}
	return string(r) + " …", true
}

func isHeading(rend string) bool {
	switch rend {
	case "title", "chapter", "subhead", "subsubhead", "book", "nikaya":
		return true
	}
	return false
}

// ---------------- search ----------------

type searchIn struct {
	Query string   `json:"query" jsonschema:"Pāli words in any script, a title (satipaṭṭhāna) or a reference (MN 10)"`
	In    []string `json:"in,omitempty" jsonschema:"only in these collections or books, by id: mula, atta, tika, anya, or for example mn, atta-dn, kn-dhp"`
	Exact bool     `json:"exact,omitempty" jsonschema:"only the words exactly as written, without their other endings; rarely needed, and it misses words joined to ti (anattāti)"`
	Page  int      `json:"page,omitempty" jsonschema:"page of the results, from 0"`
	Limit int      `json:"limit,omitempty" jsonschema:"texts on a page, 10 if not given, at most 25"`
}

type searchResult struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Kind  string `json:"kind" jsonschema:"title: its title matches; text: its words match; reference: the query names it; neighbour: the text before or after that one"`
	Path  string `json:"path,omitempty" jsonschema:"where it is: the book and chapter"`
	Coll  string `json:"collection,omitempty" jsonschema:"mula, atta, tika or anya"`
	Hits  int    `json:"hits,omitempty" jsonschema:"number of matches in this text"`
	Text  string `json:"snippet,omitempty" jsonschema:"the first match in its context"`
}

type wordForm struct {
	Form string `json:"form"`
	N    int    `json:"count"`
}

type otherForms struct {
	Total int        `json:"totalMatches" jsonschema:"matches of the same query without exact"`
	Forms []wordForm `json:"wordForms" jsonschema:"forms that are not in the results, the most frequent first (anattāti: anattā with the quotation mark ti)"`
}

type searchOut struct {
	Results []searchResult `json:"results"`
	Total   int            `json:"totalMatches" jsonschema:"matches of the words in all the texts searched"`
	Texts   int            `json:"totalTexts" jsonschema:"number of texts with matches"`
	Forms   []wordForm     `json:"wordForms,omitempty" jsonschema:"the word forms found, the most frequent first"`
	Colls   map[string]int `json:"matchesByCollection,omitempty" jsonschema:"matches in each collection, also in those that were not searched (in)"`
	Others  *otherForms    `json:"notExact,omitempty" jsonschema:"of an exact search: what it left out"`
	Words   []wordForm     `json:"wordCounts,omitempty" jsonschema:"when a phrase is rare or not found: matches of each of its words alone (with their endings); 0 is a word to correct"`
	Next    int            `json:"nextPage,omitempty"`
	Suggest []string       `json:"suggestions,omitempty" jsonschema:"similar queries that do find something"`
	Note    string         `json:"note,omitempty"`
}

func (a *App) mcpSearch(ctx context.Context, in searchIn) (out searchOut, err error) {
	out.Results = []searchResult{}
	raw := strings.TrimSpace(in.Query)
	if raw == "" {
		return out, mcpError("the query is empty")
	}
	if len(raw) > 1000 {
		return out, mcpError("the query is too long: search for a few characteristic words of the passage")
	}
	if len(in.In) > 50 {
		in.In = in.In[:50]
	}
	for i, k := range in.In {
		in.In[i] = strings.ToLower(strings.TrimSpace(k))
		if !a.eng.HasKey(in.In[i]) {
			return out, mcpError(fmt.Sprintf("there is no collection or book %q: use mula, atta, tika, anya or an id from contents", k))
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = mcpResults
	}
	limit = min(limit, mcpMaxResults)
	page := min(max(0, in.Page), 1000)

	if ref, err := a.eng.ResolveRef(ctx, raw); err == nil { // a reference has no words to search for
		n, err := a.eng.Info(ref.Key)
		if err != nil {
			return out, err
		}
		out.Results = append(out.Results, searchResult{ID: placeID(ref.Key, ref.Para), Title: n.Title, URL: a.placeURL(ref.Key, ref.Para),
			Kind: "reference", Path: pathOf(n), Coll: n.Coll})
		if ref.Approx {
			out.Note = approxNote
			for _, x := range []*engine.NodeInfo{a.neighbour(n, false), a.neighbour(n, true)} {
				if x != nil {
					k := x.Key
					out.Results = append(out.Results, searchResult{ID: k, Title: x.Title, URL: a.placeURL(k, -1), Kind: "neighbour", Path: pathOf(x), Coll: x.Coll})
				}
			}
		}
		return out, nil
	}
	q := convert.ToRoman(raw)
	if page == 0 && utf8.RuneCountInString(q) > 3 { // (na, ca are in every other title)
		titles, err := a.eng.Titles(ctx, q, in.In, 5)
		if err != nil {
			return out, err
		}
		for _, t := range titles {
			path := t.BookT
			if t.Parent != "" && t.Parent != t.BookT {
				path += " › " + t.Parent
			}
			out.Results = append(out.Results, searchResult{ID: t.Key, Title: t.Title, URL: a.placeURL(t.Key, -1), Kind: "title", Path: path, Coll: t.Coll})
		}
	}
	p := engine.MapParams{"q": q, "relax": true, "exact": in.Exact, "phrase": len(strings.Fields(q)) > 1, "sortFreq": true, "pageSize": "0",
		"groups": strconv.Itoa((page + 1) * limit), "filter": strings.Join(in.In, ",")}
	v, err := a.eng.Call(ctx, "fts", p)
	if err != nil {
		if len(out.Results) > 0 { // the titles are an answer
			out.Note = "The search of the texts failed: " + err.Error()
			return out, nil
		}
		return out, err
	}
	r := v.(*engine.FtsResult)
	out.Total, out.Texts, out.Suggest = r.Total, r.GroupsTotal, r.Suggest
	out.Total = 0 // (r.Total is of the forms that were read)
	for _, c := range r.Combos {
		out.Total += c.Freq
	}
	for _, c := range r.Combos[:min(15, len(r.Combos))] {
		out.Forms = append(out.Forms, wordForm{strings.Join(c.Words, " "), c.Freq})
	}
	first := min(page*limit, len(r.Groups))
	for _, g := range r.Groups[first:min(first+limit, len(r.Groups))] {
		c, err := a.eng.Text(ctx, g.Key, g.Para, 1)
		if err != nil {
			return out, err
		}
		s := ""
		if len(c.Paras) > 0 {
			s = snippet(readable(c.Paras[0].Text, false), r.Combos)
		}
		out.Results = append(out.Results, searchResult{ID: placeID(g.Key, g.Para), Title: g.Title, URL: a.placeURL(g.Key, g.Para), Kind: "text",
			Path: g.Path, Coll: g.Coll, Hits: g.Count, Text: s})
	}
	if first+limit < r.GroupsTotal {
		out.Next = page + 1
	}
	var notes []string
	for _, x := range r.Relaxed {
		switch x {
		case "first":
			notes = append(notes, "Only the first words of the query were searched.")
		case "marks":
			notes = append(notes, "Nothing has these exact letters: found without regard to diacritics.")
		case "near":
			notes = append(notes, "The phrase was not found: these texts have its words near each other.")
		}
	}
	if r.Truncated {
		notes = append(notes, "The query is broad: only its most frequent word forms were searched, the totals are incomplete. Search for a longer word or a phrase, or in one collection or book (in).")
	}
	if len(r.Combos) == 0 {
		notes = append(notes, "No text has these words. The texts are in Pāli: translate the query to Pāli words, use fewer words, or look a word up with dictionary.")
	}
	if page == 0 {
		notes = append(notes, a.searchHints(ctx, q, in, r, &out)...)
	}
	out.Note = strings.Join(notes, " ")
	a.stats.add("result", "mcp:"+outcomeOf(r), "", 1)
	return out, nil
}

// neighbour: the text before or after this one, not the heading of a chapter
func (a *App) neighbour(n *engine.NodeInfo, next bool) *engine.NodeInfo {
	for i := 0; i < 6; i++ {
		k := n.Prev
		if next {
			k = n.Next
		}
		x, err := a.eng.Info(k)
		if k == "" || err != nil {
			return nil
		}
		inside := slices.ContainsFunc(n.Path, func(p engine.Node) bool { return p.Key == x.Key })
		for x.Children > 0 && !next && !inside { // the chapter before: its last text
			c, err := a.eng.Children(x.Key)
			if err != nil || len(c) == 0 {
				return nil
			}
			if x, err = a.eng.Info(c[len(c)-1].Key); err != nil {
				return nil
			}
		}
		if x.Children == 0 {
			return x
		}
		n = x
	}
	return nil
}

const (
	hintTime = 3 * time.Second // for the searches of the hints, all together
	hintRare = 5               // a phrase with fewer matches gets the counts of its words
)

// searchHints: what lies next to this search, for the agent to judge whether it asked the right question: the matches
// in the other collections, the forms an exact search left out, the words of a phrase that is rare. Extra searches,
// each only where it can say something; one that fails or takes too long is left out.
func (a *App) searchHints(ctx context.Context, q string, in searchIn, r *engine.FtsResult, out *searchOut) (notes []string) {
	ctx, cancel := context.WithTimeout(ctx, hintTime)
	defer cancel()
	words := strings.Fields(q)
	find := func(q string, exact bool, filter []string) *engine.FtsResult {
		v, err := a.eng.Call(ctx, "fts", engine.MapParams{"q": q, "exact": exact, "phrase": strings.Contains(q, " "), "pageSize": "0",
			"filter": strings.Join(filter, ",")})
		if err != nil {
			return nil
		}
		return v.(*engine.FtsResult)
	}
	total := func(r *engine.FtsResult) (n int) {
		for _, c := range r.Combos {
			n += c.Freq
		}
		return n
	}

	if len(r.Relaxed) == 0 { // (else the counts would be of another query than the results)
		if all := find(q, in.Exact, nil); all != nil && len(all.Combos) > 0 {
			out.Colls = all.Colls
			if len(in.In) > 0 && total(all) > out.Total {
				notes = append(notes, fmt.Sprintf("Searched only in %s: there are %d matches in all the collections.", strings.Join(in.In, ", "), total(all)))
			}
			if all.Truncated {
				notes = append(notes, "matchesByCollection is incomplete (very many matches).")
			}
		}
	}
	if in.Exact {
		if wide := find(q, false, in.In); wide != nil && total(wide) > out.Total {
			have := map[string]bool{}
			for _, c := range r.Combos {
				have[strings.Join(c.Words, " ")] = true
			}
			o := &otherForms{Total: total(wide), Forms: []wordForm{}}
			for _, c := range wide.Combos {
				if w := strings.Join(c.Words, " "); !have[w] && len(o.Forms) < 10 {
					o.Forms = append(o.Forms, wordForm{w, c.Freq})
				}
			}
			out.Others = o
			notes = append(notes, fmt.Sprintf("Exact search: without exact there are %d matches, not %d. Words often stand joined to the next one or to the quotation mark ti (anattā: anattāti): see notExact before counting or saying that something is rare.", o.Total, out.Total))
		}
	}
	if len(words) > 1 && len(words) <= 8 && (out.Total < hintRare || len(r.Relaxed) > 0) {
		missing := []string{}
		for _, w := range words {
			one := find(w, false, in.In)
			if one == nil {
				continue
			}
			out.Words = append(out.Words, wordForm{w, total(one)})
			if len(one.Combos) == 0 {
				missing = append(missing, w)
			}
		}
		if len(missing) > 0 {
			notes = append(notes, "Not found even alone: "+strings.Join(missing, ", ")+". Check the spelling with dictionary.")
		}
	}
	return notes
}

func outcomeOf(r *engine.FtsResult) string {
	switch {
	case len(r.Combos) == 0:
		return "none"
	case len(r.Relaxed) > 0:
		return "relaxed"
	}
	return "ok"
}

var wordRe = regexp.MustCompile(`[\p{L}\p{M}]+(?:[’‘']+[\p{L}\p{M}]+)*`)

var quoteMarks = strings.NewReplacer("’", "", "‘", "", "'", "")

const snippetSide = 160

// snippet: the surroundings of the first match, which is set in bold: the words of a combination one after the other,
// or else (words near each other, a match that goes on in the next paragraph) the first word of one
func snippet(text string, combos []engine.Combo) string {
	text = strings.ReplaceAll(text, "**", "")
	byFirst := map[string][][]string{}
	for _, c := range combos {
		if len(c.Words) > 0 {
			byFirst[c.Words[0]] = append(byFirst[c.Words[0]], c.Words)
		}
	}
	at := wordRe.FindAllStringIndex(text, -1)
	words := make([]string, len(at))
	for i, w := range at {
		words[i] = engine.NormalizeWord(quoteMarks.Replace(text[w[0]:w[1]]))
	}
	from, to := 0, 0
find:
	for i, w := range words {
		for _, c := range byFirst[w] {
			if i+len(c) <= len(words) && slices.Equal(c, words[i:i+len(c)]) {
				from, to = at[i][0], at[i+len(c)-1][1]
				break find
			}
			if to == 0 {
				from, to = at[i][0], at[i][1]
			}
		}
	}
	before, after := []rune(text[:from]), []rune(text[to:])
	lead, tail := "", ""
	if len(before) > snippetSide {
		before, lead = before[len(before)-snippetSide:], "… "
		if i := strings.IndexByte(string(before), ' '); i >= 0 {
			before = []rune(string(before)[i+1:])
		}
	}
	a := string(after)
	if len(after) > snippetSide {
		a, tail = string(after[:snippetSide]), " …"
		if i := strings.LastIndexByte(a, ' '); i >= 0 {
			a = a[:i]
		}
	}
	word := text[from:to]
	if word != "" {
		word = "**" + word + "**"
	}
	return lead + string(before) + word + a + tail
}

// ---------------- fetch ----------------

type fetchIn struct {
	ID string `json:"id" jsonschema:"id from search or contents (mn-1-1-10, mn-1-1-10#p1056), a tipitaka.app url or a reference (MN 10, SN 56.11, Dhp 183)"`
}

type nodeRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type fetchMeta struct {
	Path       string    `json:"path" jsonschema:"collection, nikāya, book and chapter"`
	Coll       string    `json:"collection" jsonschema:"mula, atta, tika or anya"`
	From       int       `json:"firstParagraph"`
	To         int       `json:"lastParagraph"`
	Complete   bool      `json:"complete" jsonschema:"the text ends here; otherwise read on with next"`
	Next       string    `json:"next,omitempty" jsonschema:"id to read on with: the rest of this text, or the text after it"`
	Commentary []nodeRef `json:"commentary,omitempty" jsonschema:"texts that comment on this one"`
	Explains   *nodeRef  `json:"explains,omitempty" jsonschema:"the text this commentary explains"`
	Edition    string    `json:"edition"`
	Note       string    `json:"note,omitempty"`
}

type fetchOut struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Text  string     `json:"text"`
	URL   string     `json:"url"`
	Meta  *fetchMeta `json:"metadata,omitempty"`
}

const edition = "Chaṭṭha Saṅgāyana (CST), Vipassana Research Institute"

func (a *App) mcpFetch(ctx context.Context, in fetchIn) (out fetchOut, err error) {
	at, err := a.resolve(ctx, in.ID)
	if err != nil {
		return out, err
	}
	n := at.n
	out = fetchOut{ID: placeID(n.Key, at.para), Title: n.Title, URL: a.placeURL(n.Key, at.para)}
	m := &fetchMeta{Path: pathOf(n), Coll: n.Coll, Edition: edition}
	out.Meta = m
	if at.approx {
		m.Note = approxNote
	}
	if n.Book < 0 { // a collection has no text of its own
		parts, err := a.contentsOf(n.Key)
		if err != nil {
			return out, err
		}
		var b strings.Builder
		b.WriteString("A collection. Its parts, to be read by their ids:\n")
		for _, p := range parts {
			fmt.Fprintf(&b, "%s — %s\n", p.ID, p.Title)
		}
		out.Text, m.Complete = b.String(), true
		return out, nil
	}
	c, err := a.eng.Text(ctx, n.Key, at.para, 0)
	if err != nil {
		return out, err
	}
	var b strings.Builder
	for _, p := range c.Paras {
		s := readable(p.Text, true)
		if s == "" {
			continue
		}
		if isHeading(p.Rend) {
			b.WriteString("## ")
		}
		fmt.Fprintf(&b, "[%d] %s\n", p.Idx, s)
	}
	out.Text = strings.TrimSpace(b.String())
	m.From, m.To, m.Complete = c.From, c.To-1, c.To >= n.End
	if !m.Complete {
		m.Next = placeID(n.Key, c.To)
	} else if n.Next != "" {
		m.Next = n.Next
	}
	for _, x := range n.Commentary {
		m.Commentary = append(m.Commentary, nodeRef{x.Key, x.Title})
	}
	if n.MirrorNode != nil {
		m.Explains = &nodeRef{n.MirrorNode.Key, n.MirrorNode.Title}
	}
	return out, nil
}

// ---------------- commentary ----------------

type commentaryIn struct {
	ID   string `json:"id" jsonschema:"the passage: a paragraph (mn-1-1-10#p1056), a sutta or chapter, or a reference (MN 10, Dhp 183)"`
	Tika bool   `json:"include_tika,omitempty" jsonschema:"for a text of the Tipiṭaka: also what the Ṭīkā (the sub-commentary) says about it"`
}

type explanation struct {
	Quote string `json:"quote" jsonschema:"the words of the passage that are explained"`
	Para  int    `json:"paragraph" jsonschema:"paragraph of the passage they are in"`
	Text  string `json:"explanation" jsonschema:"what the commentary says, in Pāli"`
	Cut   bool   `json:"cut,omitempty" jsonschema:"longer than shown: fetch its id to read it all"`
	Layer string `json:"layer" jsonschema:"atta (Aṭṭhakathā) or tika (Ṭīkā)"`
	ID    string `json:"id"`
	URL   string `json:"url"`
}

type commentaryOut struct {
	ID         string        `json:"id"`
	Title      string        `json:"title"`
	URL        string        `json:"url"`
	From       int           `json:"firstParagraph"`
	To         int           `json:"lastParagraph" jsonschema:"the explanations are of the paragraphs firstParagraph to lastParagraph"`
	Items      []explanation `json:"explanations"`
	Next       string        `json:"next,omitempty" jsonschema:"id to ask for the explanations of the paragraphs after these"`
	Commentary []nodeRef     `json:"commentary,omitempty" jsonschema:"the commentaries on this text as a whole, to be read with fetch"`
	Note       string        `json:"note,omitempty"`
}

func (a *App) mcpCommentary(ctx context.Context, in commentaryIn) (out commentaryOut, err error) {
	at, err := a.resolve(ctx, in.ID)
	if err != nil {
		return out, err
	}
	n := at.n
	if n.Book < 0 {
		return out, mcpError(n.Key + " is a collection: give the id of a sutta, a chapter or a paragraph")
	}
	out = commentaryOut{ID: placeID(n.Key, at.para), Title: n.Title, URL: a.placeURL(n.Key, at.para), Items: []explanation{}}
	for _, x := range n.Commentary {
		out.Commentary = append(out.Commentary, nodeRef{x.Key, x.Title})
	}
	c, err := a.eng.Text(ctx, n.Key, at.para, 0)
	if err != nil {
		return out, err
	}
	out.From, out.To = c.From, c.To-1
	all, err := a.eng.Glosses(ctx, n.Key, c.From, c.To)
	if err != nil {
		return out, err
	}
	byPara := map[int][]engine.Gloss{}
	for _, g := range all {
		// (a quotation that begins before the passage belongs to the paragraph it begins in)
		if g.Side == "t" && g.Idx >= c.From && (n.Coll != "mula" || in.Tika || g.Kind != "mula-tika") {
			byPara[g.Idx] = append(byPara[g.Idx], g)
		}
	}
	own := map[int]string{}
	for _, p := range c.Paras {
		own[p.Idx] = p.Text
	}
	size := 0
	for i := c.From; i < c.To; i++ {
		gs := byPara[i]
		sortGlosses(gs)
		for _, g := range gs {
			if size > 2*mcpBudget { // one paragraph with very many
				out.Note = fmt.Sprintf("Paragraph %d has more explanations than fit here: read its commentary with fetch. ", i)
				break
			}
			quote := readable(span(own, g.Idx, g.S, g.EIdx, g.E), false)
			ct, err := a.eng.Text(ctx, g.Key, g.To, min(max(g.XIdx, g.ToEI)-g.To+1, 12))
			if err != nil {
				return out, err
			}
			paras := map[int]string{}
			for _, p := range ct.Paras {
				paras[p.Idx] = p.Text
			}
			endIdx, end := g.XIdx, g.X
			if endIdx < g.ToEI || (endIdx == g.ToEI && end < g.ToE) {
				endIdx, end = g.ToEI, g.ToE
			}
			if last := ct.To - 1; endIdx > last {
				endIdx, end = last, 1<<30
			}
			text, isCut := cut(readable(span(paras, g.To, g.ToS, endIdx, end), false), mcpExplain)
			layer := "atta"
			if strings.HasSuffix(g.Kind, "tika") {
				layer = "tika"
			}
			size += utf8.RuneCountInString(text) + 150
			out.Items = append(out.Items, explanation{Quote: strings.ReplaceAll(quote, "**", ""), Para: g.Idx, Text: text, Cut: isCut, Layer: layer,
				ID: placeID(g.Key, g.To), URL: a.placeURL(g.Key, g.To)})
		}
		if size > mcpBudget && i+1 < c.To {
			out.To = i
			break
		}
	}
	if out.To+1 < n.End {
		out.Next = placeID(n.Key, out.To+1)
	}
	switch {
	case len(out.Items) > 0:
		out.Note += "Explanations are matched to the words by program, and some by AI: check the context with fetch before relying on one."
	case len(out.Commentary) > 0:
		out.Note = "No word of these paragraphs is matched to an explanation. The commentaries on the whole text can be read with fetch."
	default:
		// the paragraph links (by the numbers of the edition)
		links, err := a.eng.Links(ctx, n.Key, out.From, out.To+1)
		if err != nil {
			return out, err
		}
		seen := map[string]bool{}
		for _, l := range links {
			if id := placeID(l.Key, l.To); !l.Forward && !seen[id] && len(seen) < 10 {
				seen[id] = true
				t := ""
				if x, err := a.eng.Info(l.Key); err == nil {
					t = x.Title
				}
				out.Commentary = append(out.Commentary, nodeRef{id, t})
			}
		}
		out.Note = "No commentary on these paragraphs is known here."
		if len(seen) > 0 {
			out.Note = "No word of these paragraphs is matched to an explanation, but these places comment on them: read them with fetch."
		}
	}
	return out, nil
}

func sortGlosses(gs []engine.Gloss) {
	// (few, nearly in order)
	for i := 1; i < len(gs); i++ {
		for j := i; j > 0 && gs[j].S < gs[j-1].S; j-- {
			gs[j], gs[j-1] = gs[j-1], gs[j]
		}
	}
}

// span: the text from one place to another; offsets are UTF-16 units of the stored markup, as in the browser
func span(paras map[int]string, from, s, to, e int) string {
	var parts []string
	for i := from; i <= to; i++ {
		u := utf16.Encode([]rune(paras[i]))
		lo, hi := 0, len(u)
		if i == from {
			lo = min(max(s, 0), len(u))
		}
		if i == to {
			hi = min(max(e, lo), len(u))
		}
		t := string(utf16.Decode(u[lo:hi]))
		if strings.Count(t, "**")%2 == 1 { // cut inside bold
			if strings.Count(string(utf16.Decode(u[:lo])), "**")%2 == 1 {
				t = "**" + t
			} else {
				t += "**"
			}
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, "\n")
}

// ---------------- dictionary ----------------

type dictIn struct {
	Word  string   `json:"word" jsonschema:"one Pāli word in any script; diacritics help (dhammassa, satipaṭṭhāna)"`
	Langs []string `json:"languages,omitempty" jsonschema:"languages of the other dictionaries: en (if not given), si, th, my, hi, zh, km, id, es, pt, vi, ko"`
}

type dictHead struct {
	Word         string `json:"word"`
	Pos          string `json:"partOfSpeech"`
	Grammar      string `json:"grammar,omitempty"`
	Meaning      string `json:"meaning"`
	Literal      string `json:"literalMeaning,omitempty"`
	Construction string `json:"construction,omitempty"`
	Root         string `json:"root,omitempty"`
	Sanskrit     string `json:"sanskrit,omitempty"`
}

type dictMeaning struct {
	Word string `json:"word"`
	Dict string `json:"dictionary"`
	Lang string `json:"language"`
	Text string `json:"text"`
	Cut  bool   `json:"cut,omitempty"`
}

type dictOut struct {
	Word    string        `json:"word"`
	URL     string        `json:"url"`
	Forms   []string      `json:"analysis,omitempty" jsonschema:"what this form can be: headword, part of speech, grammar"`
	Splits  []string      `json:"compound,omitempty" jsonschema:"ways to split a compound or sandhi, found by program"`
	Dpd     []dictHead    `json:"dpd,omitempty" jsonschema:"headwords of the Digital Pāḷi Dictionary"`
	Entries []dictMeaning `json:"entries,omitempty" jsonschema:"entries of the other dictionaries"`
	Suggest []string      `json:"suggestions,omitempty" jsonschema:"similar words that are in the dictionaries"`
	Note    string        `json:"note,omitempty"`
}

// the language codes of the dictionaries that are not the ISO ones
var dictLangs = map[string]string{"zh": "ch", "km": "kh", "id": "in"}

var (
	brRe    = regexp.MustCompile(`(?i)<br\s*/?>|</(?:p|div|li|tr|h\d)>`)
	htmlTag = regexp.MustCompile(`<[^>]*>`)
	nlRe    = regexp.MustCompile(`\s*\n\s*`)
)

func htmlText(s string) string {
	s = htmlTag.ReplaceAllString(brRe.ReplaceAllString(s, "\n"), "")
	return strings.TrimSpace(nlRe.ReplaceAllString(spaces.ReplaceAllString(html.UnescapeString(s), " "), "\n"))
}

func (a *App) mcpDictionary(ctx context.Context, in dictIn) (out dictOut, err error) {
	word := convert.ToRoman(strings.TrimSpace(in.Word))
	if word == "" || len(word) > 300 {
		return out, mcpError("give one Pāli word")
	}
	langs := map[string]bool{}
	for _, l := range in.Langs {
		l = strings.ToLower(strings.TrimSpace(l))
		if x := dictLangs[l]; x != "" {
			l = x
		}
		langs[l] = true
	}
	if len(langs) == 0 {
		langs["en"] = true
	}
	all, err := a.eng.Dicts(ctx)
	if err != nil {
		return out, err
	}
	codes, names := []string{"dpd"}, map[string]engine.Dict{}
	for _, d := range all {
		if langs[d.Lang] && !d.OptIn {
			codes, names[d.Code] = append(codes, d.Code), d
		}
	}
	r, err := a.eng.DictSearch(ctx, word, codes, 20)
	if err != nil {
		return out, err
	}
	out = dictOut{Word: r.Word, URL: a.cfg.Site + "/latn/dict/" + url.PathEscape(r.Word), Suggest: r.Suggest}
	for _, g := range jsonStrings(r.Grammar) {
		if len(out.Forms) < 12 {
			out.Forms = append(out.Forms, g)
		}
	}
	for _, d := range jsonStrings(r.Deconstructor) {
		if len(out.Splits) < 5 {
			out.Splits = append(out.Splits, d)
		}
	}
	for _, h := range r.Dpd[:min(8, len(r.Dpd))] {
		m := h.Meaning
		if m == "" {
			m = h.Meaning2
		}
		root := ""
		if h.Root != nil {
			root = strings.TrimSpace(h.Root.Root + " (" + h.Root.Meaning + ")")
		}
		out.Dpd = append(out.Dpd, dictHead{h.Lemma, h.Pos, h.Grammar, htmlText(m), h.MeaningLit, htmlText(h.Construction), root, h.Sanskrit})
	}
	size := 0
	for _, e := range r.Entries {
		if size > mcpBudget {
			out.Note = "There are more entries: see the url. "
			break
		}
		t, isCut := cut(htmlText(e.Meaning), mcpEntry)
		size += len(t)
		d := names[e.Dict]
		out.Entries = append(out.Entries, dictMeaning{e.Word, d.Name, d.Lang, t, isCut})
	}
	if len(out.Dpd)+len(out.Entries)+len(out.Forms)+len(out.Splits) == 0 {
		out.Note = "The word is not in the dictionaries."
	} else if len(out.Dpd)+len(out.Entries) > 0 {
		out.Note += "Name the dictionary you quote. DPD: Digital Pāḷi Dictionary, dpdict.net."
	}
	return out, nil
}

// jsonStrings: the lines of a DPD json list, of strings or of lists of strings ([[lemma, pos, grammar], ...])
func jsonStrings(raw json.RawMessage) []string {
	var flat []string
	if json.Unmarshal(raw, &flat) == nil {
		return flat
	}
	flat = nil // (the failed attempt left an empty string for every row)
	var rows [][]string
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	for _, r := range rows {
		flat = append(flat, strings.Join(r, " · "))
	}
	return flat
}

// ---------------- contents ----------------

type contentsIn struct {
	ID string `json:"id,omitempty" jsonschema:"a collection, nikāya, book or chapter: mula, dn, mn-1, SN 56; nothing for the collections"`
}

type part struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Parts int    `json:"parts,omitempty" jsonschema:"how many parts it has itself"`
}

type contentsOut struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
	Path  string `json:"path,omitempty"`
	Parts []part `json:"parts"`
	Note  string `json:"note,omitempty"`
}

func (a *App) contentsOf(key string) ([]part, error) {
	ns, err := a.eng.Children(key)
	if err != nil {
		return nil, err
	}
	out := []part{}
	for _, n := range ns {
		out = append(out, part{n.Key, n.Title, n.Children})
	}
	return out, nil
}

func (a *App) mcpContents(ctx context.Context, in contentsIn) (out contentsOut, err error) {
	key := ""
	if strings.TrimSpace(in.ID) != "" {
		at, err := a.resolve(ctx, in.ID)
		if err != nil {
			return out, err
		}
		key = at.n.Key
		out.ID, out.Title, out.Path = key, at.n.Title, pathOf(at.n)
	}
	if out.Parts, err = a.contentsOf(key); err != nil {
		return out, err
	}
	if len(out.Parts) == 0 {
		out.Note = "It has no parts: read it with fetch."
	}
	return out, nil
}
