package engine

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"unicode/utf8"
)

const (
	paraIDShift  = 1 << 20 // must match build/write-db.ts PARA_ID_SHIFT
	maxTextCount = 400     // paragraphs of a call that asks for a number of them
	// A chunk is what the reader loads at a time: the first of a text, and the next / previous one while scrolling.
	// It is an amount of text, not a number of paragraphs: 150 paragraphs are 6,000 characters of verses and up to
	// 220,000 of commentary prose. A chunk ends with the paragraph that brings it to textBudget characters (several
	// screens), and has at most maxChunkParas paragraphs (lists of one word paragraphs).
	textBudget    = 10000
	maxChunkParas = 150
)

// Para is a stored paragraph (text is markup, see shared/markup.ts).
type Para struct {
	Idx  int    `json:"i"`
	Node string `json:"k"` // key of the node it belongs to
	Rend string `json:"r"`
	Num  string `json:"n,omitempty"`
	Text string `json:"t"`
}

// TextChunk is a window of paragraphs of a book.
type TextChunk struct {
	Book  Book   `json:"book"`
	From  int    `json:"from"`
	To    int    `json:"to"` // exclusive
	Paras []Para `json:"paras"`
	// the nodes starting inside the window (headings / anchors)
	Nodes []Node `json:"nodes"`
}

// Text returns paragraphs of the book of key. from < 0 starts at the node. count > 0 is that many paragraphs (the
// passage of a link or a gloss); count <= 0 is a chunk to read: the rest of the node, as far as a chunk goes
// (chunkEnd). The window never extends past the book.
func (e *Engine) Text(ctx context.Context, key string, from, count int) (*TextChunk, error) {
	n, b, err := e.textNode(key)
	if err != nil {
		return nil, err
	}
	if from < 0 {
		from = n.Start
	}
	from = min(from, b.ParaCount-1)
	if count <= 0 {
		return e.textRange(ctx, b, from, min(n.End, from+maxChunkParas, b.ParaCount), textBudget, false)
	}
	return e.textRange(ctx, b, from, min(from+min(count, maxTextCount), b.ParaCount), 0, false)
}

// TextNext returns the chunk that starts at paragraph from of the book of key (reading on, past the end of the node);
// TextPrev the chunk that ends before it (reading back).
func (e *Engine) TextNext(ctx context.Context, key string, from int) (*TextChunk, error) {
	_, b, err := e.textNode(key)
	if err != nil {
		return nil, err
	}
	from = max(0, min(from, b.ParaCount-1))
	return e.textRange(ctx, b, from, min(from+maxChunkParas, b.ParaCount), textBudget, false)
}

func (e *Engine) TextPrev(ctx context.Context, key string, before int) (*TextChunk, error) {
	_, b, err := e.textNode(key)
	if err != nil {
		return nil, err
	}
	before = max(1, min(before, b.ParaCount))
	return e.textRange(ctx, b, max(0, before-maxChunkParas), before, textBudget, true)
}

func (e *Engine) textNode(key string) (*Node, Book, error) {
	n, err := e.node(key)
	if err != nil {
		return nil, Book{}, err
	}
	if n.Book < 0 {
		return nil, Book{}, &ParamError{"not a text node"}
	}
	return n, e.books[n.Book], nil
}

// textRange reads the paragraphs [from, to) of a book. budget > 0 makes it a chunk: it ends with the paragraph that
// brings it to that many characters - counted from `to` backwards when back is set (the chunk before a place).
func (e *Engine) textRange(ctx context.Context, b Book, from, to, budget int, back bool) (*TextChunk, error) {
	order := "id"
	if back {
		order = "id DESC"
	}
	rows, err := e.text.QueryContext(ctx, "SELECT idx, node_id, rend, num, text FROM para WHERE id >= ? AND id < ? ORDER BY "+order,
		b.ID*paraIDShift+from, b.ID*paraIDShift+to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	c := &TextChunk{Book: b, From: from, To: to, Paras: []Para{}, Nodes: []Node{}}
	chars := 0
	for rows.Next() {
		var p Para
		var nodeID int
		if err := rows.Scan(&p.Idx, &nodeID, &p.Rend, &p.Num, &p.Text); err != nil {
			return nil, err
		}
		p.Node = e.nodes[nodeID].Key
		c.Paras = append(c.Paras, p)
		if chars += utf8.RuneCountInString(p.Text); budget > 0 && chars >= budget {
			if back {
				c.From = p.Idx
			} else {
				c.To = p.Idx + 1
			}
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if back {
		slices.Reverse(c.Paras)
	}
	c.Nodes = e.nodesStartingIn(b.ID, c.From, c.To)
	return c, nil
}

// nodesStartingIn lists the nodes of a book whose start is in [from, to), in tree order.
func (e *Engine) nodesStartingIn(book, from, to int) []Node {
	out := []Node{}
	ids := e.bookNodes[book]
	i := sort.Search(len(ids), func(k int) bool { return e.nodes[ids[k]].Start >= from })
	for ; i < len(ids) && e.nodes[ids[i]].Start < to; i++ {
		out = append(out, e.nodes[ids[i]])
	}
	return out
}

// NodeAt returns the deepest node containing the paragraph (book, idx).
func (e *Engine) NodeAt(ctx context.Context, book, idx int) (*Node, error) {
	var id int
	err := e.text.QueryRowContext(ctx, "SELECT node_id FROM para WHERE id = ?", book*paraIDShift+idx).Scan(&id)
	if err != nil {
		return nil, ErrNotFound
	}
	n := e.nodes[id]
	return &n, nil
}

// nodeKey is the key of a node id read from the database ("": no such node, or NULL from a LEFT JOIN).
func (e *Engine) nodeKey(id sql.NullInt64) string {
	if !id.Valid || id.Int64 < 0 || id.Int64 >= int64(len(e.nodes)) {
		return ""
	}
	return e.nodes[id.Int64].Key
}

// Link is a paragraph level mūla/aṭṭhakathā/ṭīkā link.
type Link struct {
	Idx     int    `json:"i"` // paragraph in the requested range
	Book    int    `json:"b"` // other side
	To      int    `json:"t"` // other side paragraph
	Key     string `json:"k"` // node of the other side paragraph
	Kind    string `json:"kind"`
	Source  string `json:"src"`
	Forward bool   `json:"fwd"` // true: requested paragraph comments on the other side
}

// Links returns the links of the paragraphs [from, to) of the book of key in both directions.
func (e *Engine) Links(ctx context.Context, key string, from, to int) ([]Link, error) {
	n, err := e.node(key)
	if err != nil {
		return nil, err
	}
	if n.Book < 0 {
		return []Link{}, nil
	}
	if from < 0 {
		from, to = n.Start, n.End
	}
	if to-from > 2000 {
		to = from + 2000
	}
	out := []Link{}
	// the node of the other side's paragraph comes with the row (a query per row would need a second connection
	// while this one is held: pool_test.go)
	q := func(sqlText string, fwd bool) error {
		rows, err := e.text.QueryContext(ctx, sqlText, paraIDShift, n.Book, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l Link
			var node sql.NullInt64
			if err := rows.Scan(&l.Idx, &l.Book, &l.To, &l.Kind, &l.Source, &node); err != nil {
				return err
			}
			l.Forward = fwd
			l.Key = e.nodeKey(node)
			out = append(out, l)
		}
		return rows.Err()
	}
	if err := q(`SELECT l.from_idx, l.to_book, l.to_idx, l.kind, l.source, p.node_id FROM para_link l
		LEFT JOIN para p ON p.id = l.to_book * ? + l.to_idx WHERE l.from_book = ? AND l.from_idx >= ? AND l.from_idx < ?`, true); err != nil {
		return nil, err
	}
	if err := q(`SELECT l.to_idx, l.from_book, l.from_idx, l.kind, l.source, p.node_id FROM para_link l
		LEFT JOIN para p ON p.id = l.from_book * ? + l.from_idx WHERE l.to_book = ? AND l.to_idx >= ? AND l.to_idx < ?`, false); err != nil {
		return nil, err
	}
	return out, nil
}

// Gloss is a word level alignment: a commentary lemma and the words it quotes (build/align, table gloss).
// Spans are [paragraph:offset, paragraph:offset) in UTF-16 code units of the stored paragraph markup.
type Gloss struct {
	ID   int     `json:"g"`
	Side string  `json:"side"` // "t": the requested text has the quoted words, "c": it has the lemma
	Idx  int     `json:"i"`    // span in the requested text
	S    int     `json:"s"`
	EIdx int     `json:"ei"`
	E    int     `json:"e"`
	Book int     `json:"b"` // other side span
	To   int     `json:"t"`
	ToS  int     `json:"ts"`
	ToEI int     `json:"tei"`
	ToE  int     `json:"te"`
	XIdx int     `json:"xi"` // end of the explanation in the commentary [xi:x)
	X    int     `json:"x"`
	Key  string  `json:"k"` // node of the other side's first paragraph
	Kind string  `json:"kind"`
	Src  string  `json:"src"`
	Conf float64 `json:"conf"`
}

// glossSpill: a lemma (merged verse lines) or a quoted passage ("tiādi") can start before the requested range
const glossSpill = 20

// Glosses returns the glosses touching the paragraphs [from, to) of the book of key, from both sides.
func (e *Engine) Glosses(ctx context.Context, key string, from, to int) ([]Gloss, error) {
	n, err := e.node(key)
	if err != nil {
		return nil, err
	}
	if n.Book < 0 {
		return []Gloss{}, nil
	}
	if from < 0 {
		from, to = n.Start, n.End
	}
	if to-from > 2000 {
		to = from + 2000
	}
	out := []Gloss{}
	keys := map[[2]int]string{}
	q := func(sqlText, side string) error {
		rows, err := e.text.QueryContext(ctx, sqlText, n.Book, from-glossSpill, to, from)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			g := Gloss{Side: side}
			if err := rows.Scan(&g.ID, &g.Idx, &g.S, &g.EIdx, &g.E, &g.Book, &g.To, &g.ToS, &g.ToEI, &g.ToE, &g.XIdx, &g.X, &g.Kind, &g.Src, &g.Conf); err != nil {
				return err
			}
			out = append(out, g)
		}
		return rows.Err()
	}
	if err := q(`SELECT id, c_idx, c_s, c_eidx, c_e, t_book, t_idx, t_s, t_eidx, t_e, x_eidx, x_e, kind, src, conf FROM gloss
		WHERE c_book = ? AND c_idx >= ? AND c_idx < ? AND c_eidx >= ?`, "c"); err != nil {
		return nil, err
	}
	if err := q(`SELECT id, t_idx, t_s, t_eidx, t_e, c_book, c_idx, c_s, c_eidx, c_e, x_eidx, x_e, kind, src, conf FROM gloss
		WHERE t_book = ? AND t_idx >= ? AND t_idx < ? AND t_eidx >= ?`, "t"); err != nil {
		return nil, err
	}
	for i := range out {
		k := [2]int{out[i].Book, out[i].To}
		key, ok := keys[k]
		if !ok {
			if t, err := e.NodeAt(ctx, k[0], k[1]); err == nil {
				key = t.Key
			}
			keys[k] = key
		}
		out[i].Key = key
	}
	return out, nil
}

// LegacyTarget is the new location of a v2 file id + line.
type LegacyTarget struct {
	Key  string `json:"key"`
	Para int    `json:"para"`
}

// Legacy maps a v2 location (file id, 1 based line, 0 = file start) to a key and paragraph.
func (e *Engine) Legacy(ctx context.Context, file string, line int) (*LegacyTarget, error) {
	var t LegacyTarget
	var at int
	err := e.text.QueryRowContext(ctx, "SELECT key, para, line FROM legacy WHERE file = ? AND line <= ? ORDER BY line DESC LIMIT 1", file, line).Scan(&t.Key, &t.Para, &at)
	if err != nil {
		return nil, ErrNotFound
	}
	if n, err := e.node(t.Key); err == nil && line > at {
		// lines after the heading: move forward roughly one paragraph per line, inside the node
		t.Para += line - at
		if t.Para >= n.End {
			t.Para = n.End - 1
		}
	}
	return &t, nil
}
