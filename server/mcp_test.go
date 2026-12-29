package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"tipitaka.app/server/engine"
)

func mcpClient(t *testing.T) (*mcp.ClientSession, string) {
	t.Helper()
	srv := httptest.NewServer(testApp(t).Handler())
	t.Cleanup(srv.Close)
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, srv.URL
}

// callTool: the structured result; the text of the answer must be the same json (older clients read that)
func callTool[Out any](t *testing.T, s *mcp.ClientSession, name string, args map[string]any) Out {
	t.Helper()
	r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s %v: %v", name, args, err)
	}
	text := r.Content[0].(*mcp.TextContent).Text
	if r.IsError {
		t.Fatalf("%s %v: %s", name, args, text)
	}
	var out, same Out
	b, _ := json.Marshal(r.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(text), &same); err != nil {
		t.Fatalf("%s: the text is not the json: %v", name, err)
	}
	return out
}

func toolError(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s %v: a protocol error, not one the agent can read: %v", name, args, err)
	}
	if !r.IsError {
		t.Fatalf("%s %v: no error", name, args)
	}
	return r.Content[0].(*mcp.TextContent).Text
}

func TestMCPTools(t *testing.T) {
	s, _ := mcpClient(t)
	l, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, x := range l.Tools {
		names = append(names, x.Name)
		if x.Annotations == nil || !x.Annotations.ReadOnlyHint || x.OutputSchema == nil || x.Description == "" {
			t.Errorf("tool %s: %+v", x.Name, x)
		}
	}
	if strings.Join(names, " ") != "commentary contents dictionary fetch search" {
		t.Errorf("tools %v", names)
	}
	if !strings.Contains(s.InitializeResult().Instructions, "Pāli only") {
		t.Error("no instructions")
	}
}

func TestMCPSearchFetch(t *testing.T) {
	s, _ := mcpClient(t)
	r := callTool[searchOut](t, s, "search", map[string]any{"query": "bhikkhave", "in": []string{"mula"}})
	if r.Total == 0 || r.Texts == 0 || len(r.Forms) == 0 {
		t.Fatalf("search %+v", r)
	}
	for _, x := range r.Results {
		if x.Kind != "text" {
			continue
		}
		if x.Coll != "mula" || !strings.Contains(x.Text, "**") || x.URL != "https://tipitaka.app/latn/"+x.ID || strings.ContainsAny(x.Text, "|{") {
			t.Errorf("result %+v", x)
		}
		f := callTool[fetchOut](t, s, "fetch", map[string]any{"id": x.ID}) // what search returns can be fetched
		_, para, _ := strings.Cut(x.ID, "#p")
		if !strings.Contains(f.Text, "["+para+"] ") || f.URL == "" || f.Meta.Path == "" {
			t.Errorf("fetch %s: %+v", x.ID, f)
		}
	}
	// pages do not repeat
	p0 := callTool[searchOut](t, s, "search", map[string]any{"query": "dhamma", "limit": 2})
	p1 := callTool[searchOut](t, s, "search", map[string]any{"query": "dhamma", "limit": 2, "page": 1})
	seen := map[string]bool{}
	for _, x := range append(p0.Results, p1.Results...) {
		if x.Kind == "text" && seen[x.ID] {
			t.Errorf("%s on two pages", x.ID)
		}
		seen[x.ID] = true
	}
	if p0.Next != 1 || len(p1.Results) != 2 {
		t.Errorf("pages: next %d, second page %d", p0.Next, len(p1.Results))
	}
	// any script, titles
	if x := callTool[searchOut](t, s, "search", map[string]any{"query": "බ්‍රහ්මජාල"}); len(x.Results) == 0 || x.Results[0].ID != "dn-1-1" || x.Results[0].Kind != "title" {
		t.Errorf("title in sinhala script: %+v", x.Results)
	}
	// nothing found is an answer that says what to do
	if x := callTool[searchOut](t, s, "search", map[string]any{"query": "mindfulness of breathing"}); len(x.Results) != 0 || !strings.Contains(x.Note, "Pāli") {
		t.Errorf("english: %+v", x)
	}
	if e := toolError(t, s, "search", map[string]any{"query": "dhamma", "in": []string{"nope"}}); !strings.Contains(e, "nope") {
		t.Error(e)
	}
}

func TestMCPFetch(t *testing.T) {
	s, _ := mcpClient(t)
	// the whole sutta in parts, each paragraph once
	id, last, parts := "DN 1", -1, 0
	for parts < 200 {
		f := callTool[fetchOut](t, s, "fetch", map[string]any{"id": id})
		if last >= 0 && f.Meta.From != last+1 {
			t.Fatalf("%s: begins at %d after %d", id, f.Meta.From, last)
		}
		if strings.ContainsAny(f.Text, "|{}") {
			t.Fatalf("%s: markup in the text", id)
		}
		parts++
		last = f.Meta.To
		if f.Meta.Complete {
			break
		}
		if !strings.HasPrefix(f.Meta.Next, "dn-1-1#p") {
			t.Fatalf("next %q", f.Meta.Next)
		}
		id = f.Meta.Next
	}
	if parts < 2 || parts == 200 {
		t.Fatalf("%d parts", parts)
	}
	first := callTool[fetchOut](t, s, "fetch", map[string]any{"id": "https://tipitaka.app/sinh/dn-1-1"})
	if first.ID != "dn-1-1" || !strings.Contains(first.Text, "## ") || !strings.Contains(first.Text, "[PTS 1.") || len(first.Meta.Commentary) == 0 {
		t.Errorf("url: %+v %.200s", first.Meta, first.Text)
	}
	// a collection lists its parts
	if f := callTool[fetchOut](t, s, "fetch", map[string]any{"id": "mula"}); !strings.Contains(f.Text, "vp — ") {
		t.Errorf("collection: %s", f.Text)
	}
	for _, bad := range []string{"xyz", "DN 99", "dn-1-1#p99999999", "", "MN 0", "' OR 1=1"} {
		if e := toolError(t, s, "fetch", map[string]any{"id": bad}); strings.Contains(e, "internal") {
			t.Errorf("%q: %s", bad, e)
		}
	}
}

func TestMCPCommentary(t *testing.T) {
	s, _ := mcpClient(t)
	r := callTool[commentaryOut](t, s, "commentary", map[string]any{"id": "dn-1-1"})
	if len(r.Items) < 5 || r.Next == "" {
		t.Fatalf("commentary %d items, next %q", len(r.Items), r.Next)
	}
	para := map[int]string{}
	f := callTool[fetchOut](t, s, "fetch", map[string]any{"id": "dn-1-1"})
	for _, l := range strings.Split(f.Text, "\n") {
		for _, x := range r.Items {
			if strings.Contains(l, "["+itoa(x.Para)+"] ") {
				para[x.Para] = pagesOut(strings.ReplaceAll(l, "**", ""))
			}
		}
	}
	inText := 0
	for _, x := range r.Items {
		if x.Layer != "atta" || !strings.HasPrefix(x.ID, "atta-dn-1-") || x.Quote == "" || x.Text == "" || strings.ContainsAny(x.Quote+x.Text, "|{}") ||
			x.Para < r.From || x.Para > r.To || strings.Count(x.Text, "**")%2 != 0 && !x.Cut {
			t.Errorf("item %+v", x)
		}
		if strings.Contains(para[x.Para], strings.Split(x.Quote, "\n")[0]) {
			inText++
		}
	}
	if inText < len(r.Items)*9/10 { // the quoted words are those of the paragraph
		t.Errorf("%d of %d quotes are in their paragraph", inText, len(r.Items))
	}
	next := callTool[commentaryOut](t, s, "commentary", map[string]any{"id": r.Next})
	if next.From != r.To+1 {
		t.Errorf("next begins at %d after %d", next.From, r.To)
	}
	if e := toolError(t, s, "commentary", map[string]any{"id": "mula"}); !strings.Contains(e, "collection") {
		t.Error(e)
	}
}

func TestMCPDictionaryContents(t *testing.T) {
	s, _ := mcpClient(t)
	d := callTool[dictOut](t, s, "dictionary", map[string]any{"word": "dhammassa"})
	if len(d.Dpd) == 0 || len(d.Forms) == 0 || !strings.Contains(d.Forms[0], "dhamma") {
		t.Errorf("dhammassa: %+v", d)
	}
	d = callTool[dictOut](t, s, "dictionary", map[string]any{"word": "dhamma"})
	for _, e := range d.Entries {
		if e.Lang != "en" || e.Dict == "" || htmlTag.MatchString(e.Text) {
			t.Errorf("entry %+v", e)
		}
	}
	if d = callTool[dictOut](t, s, "dictionary", map[string]any{"word": "ธมฺม", "languages": []string{"th"}}); len(d.Entries) == 0 || d.Entries[0].Lang != "th" {
		t.Errorf("thai: %+v", d)
	}
	if d = callTool[dictOut](t, s, "dictionary", map[string]any{"word": "xqzzv"}); d.Note == "" {
		t.Error("unknown word: no note")
	}
	if c := callTool[contentsOut](t, s, "contents", nil); len(c.Parts) != 4 || c.Parts[0].ID != "mula" {
		t.Errorf("contents: %+v", c)
	}
	if c := callTool[contentsOut](t, s, "contents", map[string]any{"id": "dn-1"}); len(c.Parts) == 0 || c.Path == "" {
		t.Errorf("contents dn-1: %+v", c)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func pagesOut(s string) string {
	return spaces.ReplaceAllString(regexp.MustCompile(`\[PTS [\d.]+\]`).ReplaceAllString(s, ""), " ")
}

// the endpoint behind nginx (another Host on 127.0.0.1), from a browser, opened by a person
func TestMCPHTTP(t *testing.T) {
	_, base := mcpClient(t)
	do := func(method, body string, h map[string]string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(method, base+"/mcp", strings.NewReader(body))
		req.Host = "tipitaka.app"
		for k, v := range h {
			req.Header.Set(k, v)
		}
		c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, string(b)
	}
	post := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Origin": "https://example.org"}
	res, body := do("POST", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`, post)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") || !strings.Contains(body, "tipitaka-app") || res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("initialize: %d %v %s", res.StatusCode, res.Header, body)
	}
	// no session: a call without initialize works
	res, body = do("POST", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fetch","arguments":{"id":"DN 2"}}}`, post)
	if res.StatusCode != 200 || !strings.Contains(body, "dn-1-2") {
		t.Errorf("call: %d %.300s", res.StatusCode, body)
	}
	if res, _ = do("POST", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"`+strings.Repeat("a", 80<<10)+`"}}}`, post); res.StatusCode != 413 {
		t.Errorf("big body: %d", res.StatusCode)
	}
	if res, _ = do("OPTIONS", "", map[string]string{"Origin": "https://example.org", "Access-Control-Request-Headers": "content-type, mcp-protocol-version"}); res.StatusCode != 204 || !strings.Contains(res.Header.Get("Access-Control-Allow-Headers"), "mcp-protocol-version") {
		t.Errorf("preflight: %d %v", res.StatusCode, res.Header)
	}
	if res, _ = do("GET", "", map[string]string{"Accept": "text/html"}); res.StatusCode != 302 || res.Header.Get("Location") != "/latn/help#agents" {
		t.Errorf("a person: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestSnippet(t *testing.T) {
	phrase := []engine.Combo{{Words: []string{"sabbe", "dhammā"}}}
	if s := snippet("‘‘**Sabbe** saṅkhārā aniccā; sabbe dhammā anattā’’ti.", phrase); s != "‘‘Sabbe saṅkhārā aniccā; **sabbe dhammā** anattā’’ti." {
		t.Error(s)
	}
	if s := snippet("Dhammā nāma sabbe honti", phrase); s != "Dhammā nāma **sabbe** honti" { // near each other
		t.Error(s)
	}
	if s := snippet("Evaṃ me sutaṃ", phrase); s != "Evaṃ me sutaṃ" {
		t.Error(s)
	}
}

func TestJSONStrings(t *testing.T) {
	for in, want := range map[string]string{`["a","b"]`: "a|b", `[["a","n"],["b","v"]]`: "a · n|b · v", `[]`: "", ``: ""} {
		if got := strings.Join(jsonStrings([]byte(in)), "|"); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

// what lies next to a search, for the agent to correct it
func TestMCPSearchHints(t *testing.T) {
	s, _ := mcpClient(t)
	wide := callTool[searchOut](t, s, "search", map[string]any{"query": "bhikkhu"})
	sum := 0
	for _, n := range wide.Colls {
		sum += n
	}
	if sum != wide.Total || len(wide.Colls) < 2 || wide.Others != nil || wide.Words != nil {
		t.Errorf("by collection %v, total %d, %+v %v", wide.Colls, wide.Total, wide.Others, wide.Words)
	}
	exact := callTool[searchOut](t, s, "search", map[string]any{"query": "bhikkhu", "exact": true})
	if exact.Others == nil || exact.Others.Total != wide.Total || len(exact.Others.Forms) == 0 || !strings.Contains(exact.Note, "without exact") {
		t.Fatalf("exact: %+v", exact.Others)
	}
	for _, f := range exact.Others.Forms {
		if f.Form == "bhikkhu" || f.N == 0 {
			t.Errorf("form %+v", f)
		}
	}
	in := callTool[searchOut](t, s, "search", map[string]any{"query": "bhikkhu", "in": []string{"mula"}})
	if in.Colls["mula"] != in.Total || in.Colls["atta"] != wide.Colls["atta"] || !strings.Contains(in.Note, "Searched only in mula") {
		t.Errorf("in: %v %d %s", in.Colls, in.Total, in.Note)
	}
	none := callTool[searchOut](t, s, "search", map[string]any{"query": "bhikkhu xqzzv"})
	if len(none.Words) != 2 || none.Words[0].N != wide.Total || none.Words[1].N != 0 || !strings.Contains(none.Note, "even alone: xqzzv") {
		t.Errorf("words: %+v %s", none.Words, none.Note)
	}
	// the hints are of the query: not on its next pages
	if p1 := callTool[searchOut](t, s, "search", map[string]any{"query": "bhikkhu", "page": 1}); p1.Colls != nil {
		t.Errorf("page 1: %v", p1.Colls)
	}
}
