package engine

import (
	"errors"
	"testing"
)

func TestResolveRef(t *testing.T) {
	e := fixture(t)
	for _, c := range []struct {
		ref, key string
		para     int
		approx   bool
	}{
		{"DN 1", "dn-1-1", -1, false}, {"dn1", "dn-1-1", -1, false}, {"D. 2", "dn-1-2", -1, false}, {"MN 1", "mn-1-1-1", -1, false},
		{"Dhp 1", "kn-dhp-1", 4, false}, {"Dhp 183", "kn-dhp-14", 414, false},
		// not in the fixture: TIPITAKA_DB=../../db
		{"MN 10", "mn-1-1-10", -1, false}, {"SN 56.11", "sn-5-12-2-1", -1, true}, {"SN 56", "sn-5-12", -1, false},
	} {
		if !e.HasKey(c.key) {
			continue
		}
		r, err := e.ResolveRef(ctx, c.ref)
		if err != nil || r.Key != c.key || r.Para != c.para || r.Approx != c.approx {
			t.Errorf("%s: %+v %v", c.ref, r, err)
		}
	}
	for _, s := range []string{"", "dhamma", "MN", "MN 0", "MN 999", "Dhp 9999", "XY 3", "evaṃ me sutaṃ", "10"} {
		if r, err := e.ResolveRef(ctx, s); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %+v %v", s, r, err)
		}
	}
}
