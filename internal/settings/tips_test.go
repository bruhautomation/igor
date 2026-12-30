package settings

import (
	"strings"
	"testing"
)

// Every setting is explained, and nothing is explained that is not there.
func TestTips(t *testing.T) {
	has := map[string]bool{}
	for _, d := range append(append([]Def{}, List...), Buttons([]string{"power", "volume-up", "action"}, nil)...) {
		has[d.Key] = true
		if tip := d.Tip(); !strings.HasSuffix(tip, ".") || len(tip) > 260 {
			t.Errorf("%s: %q", d.Key, tip)
		}
	}
	for k := range tips {
		if !has[k] {
			t.Errorf("%s is explained, but there is no such setting", k)
		}
	}
	for _, g := range Groups {
		if g.Line == "" {
			t.Errorf("the page %s is not explained", g.ID)
		}
	}
}
