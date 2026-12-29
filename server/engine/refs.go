package engine

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

// References to the texts as books and AI agents write them: "MN 10", "SN 56.11", "AN 4.77", "Dhp 183". The keys of
// this edition (CST) count inside its volumes (MN 10 = mn-1-1-10).

// Ref is what a reference points to.
type Ref struct {
	Key  string
	Para int // -1: the start of the node
	// Approx: the number is counted in this edition, others can differ by a few
	Approx bool
}

var refRe = regexp.MustCompile(`(?i)^\s*([a-zāīūñṭḍṇḷṃ]+)\.?\s*(\d+)(?:\s*[.:]\s*(\d+))?(?:\s*[.:]\s*(\d+))?\s*$`)

// books with one running number of suttas / verses (Para.Num)
var refNumbered = map[string]string{"dhp": "kn-dhp", "dhammapada": "kn-dhp", "snp": "kn-snp", "thag": "kn-thag",
	"thig": "kn-thig", "iti": "kn-iti", "it": "kn-iti", "ud": "kn-ud"}

var refNikaya = map[string]string{"dn": "dn", "digha": "dn", "d": "dn", "mn": "mn", "majjhima": "mn", "m": "mn", "sn": "sn", "samyutta": "sn", "s": "sn",
	"an": "an", "anguttara": "an", "a": "an"}

// ResolveRef finds the text of a reference; ErrNotFound when it is none or points nowhere.
func (e *Engine) ResolveRef(ctx context.Context, s string) (*Ref, error) {
	m := refRe.FindStringSubmatch(s)
	if m == nil {
		return nil, ErrNotFound
	}
	name := Fold(strings.ToLower(m[1]))
	a, _ := strconv.Atoi(m[2])
	b, _ := strconv.Atoi(m[3])
	if a < 1 {
		return nil, ErrNotFound
	}
	if root, ok := refNumbered[name]; ok {
		if b > 0 { // Ud 1.10, Snp 4.2: chapter and sutta are the key
			key := root + "-" + m[2] + "-" + m[3]
			if m[4] != "" {
				key += "-" + m[4]
			}
			if e.HasKey(key) {
				return &Ref{Key: key, Para: -1}, nil
			}
			return nil, ErrNotFound
		}
		return e.refNum(ctx, root, a, root == "kn-snp" || root == "kn-thag" || root == "kn-thig")
	}
	root := refNikaya[name]
	i, ok := e.byKey[root]
	if root == "" || !ok {
		return nil, ErrNotFound
	}
	switch root {
	case "dn", "mn": // the nth sutta of the nikāya
		if b > 0 { // (MN 10.3: a section number of a translation)
			return e.refNth(e.refSuttas(i), a, true)
		}
		return e.refNth(e.refSuttas(i), a, false)
	case "an": // the nipāta and the running number in it
		key := "an-" + m[2]
		if !e.HasKey(key) {
			return nil, ErrNotFound
		}
		if b == 0 {
			return &Ref{Key: key, Para: -1}, nil
		}
		return e.refNum(ctx, key, b, true)
	default: // sn: the nth saṃyutta (over the volumes) and the sutta in it
		var sams []int
		for _, book := range e.children[i] {
			for _, c := range e.children[book] {
				if strings.Contains(e.nodes[c].fold, "samyutta") {
					sams = append(sams, c)
				}
			}
		}
		if a > len(sams) {
			return nil, ErrNotFound
		}
		if b == 0 {
			return &Ref{Key: e.nodes[sams[a-1]].Key, Para: -1}, nil
		}
		return e.refNth(e.refSuttas(sams[a-1]), b, true)
	}
}

var titleRange = regexp.MustCompile(`^\(?(\d+)\)?\s*[-–]\s*(\d+)\.`)

// refNth: the nth of these suttas; a heading of several ("2-11. ...suttādi") counts as many
func (e *Engine) refNth(suttas []int, n int, approx bool) (*Ref, error) {
	at := 0
	for _, s := range suttas {
		at++
		if m := titleRange.FindStringSubmatch(e.nodes[s].Title); m != nil {
			from, _ := strconv.Atoi(m[1])
			if to, _ := strconv.Atoi(m[2]); to > from {
				at += to - from
			}
		}
		if at >= n {
			return &Ref{Key: e.nodes[s].Key, Para: -1, Approx: approx}, nil
		}
	}
	return nil, ErrNotFound
}

// refSuttas: the suttas below a nikāya or a saṃyutta: what is not a volume or a chapter (a vagga)
func (e *Engine) refSuttas(i int) []int {
	var out []int
	for _, c := range e.children[i] {
		chapter := e.nodes[c].Kind == "book" || strings.Contains(e.nodes[c].fold, "vagg")
		for _, cc := range e.children[c] {
			chapter = chapter || strings.Contains(e.nodes[cc].fold, "sutta")
		}
		if chapter && len(e.children[c]) > 0 {
			out = append(out, e.refSuttas(c)...)
		} else {
			out = append(out, c)
		}
	}
	return out
}

// refNum: the paragraph with this number in a book (also inside a range: 304-783)
func (e *Engine) refNum(ctx context.Context, key string, num int, approx bool) (*Ref, error) {
	n, err := e.node(key)
	if err != nil || n.Book < 0 {
		return nil, ErrNotFound
	}
	rows, err := e.text.QueryContext(ctx, "SELECT idx, num FROM para WHERE id >= ? AND id < ? AND num != '' ORDER BY id",
		n.Book*paraIDShift+n.Start, n.Book*paraIDShift+n.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var idx int
		var s string
		if err := rows.Scan(&idx, &s); err != nil {
			return nil, err
		}
		lo, hi, isRange := strings.Cut(s, "-")
		from, _ := strconv.Atoi(lo)
		to := from
		if isRange {
			to, _ = strconv.Atoi(hi)
		}
		if num >= from && num <= to {
			at, err := e.NodeAt(ctx, n.Book, idx)
			if err != nil {
				return nil, err
			}
			return &Ref{Key: at.Key, Para: idx, Approx: approx}, nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return nil, ErrNotFound
}
