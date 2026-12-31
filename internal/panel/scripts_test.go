package panel

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The page's scripts share one space for names: a function of one would silently take the place of another's.
func TestScriptNames(t *testing.T) {
	files, err := filepath.Glob("*.js")
	if err != nil || len(files) < 5 {
		t.Fatal(files, err)
	}
	name := regexp.MustCompile(`(?m)^(?:async )?(?:function|const|let|var|class) +([\w$]+)`)
	in := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range name.FindAllStringSubmatch(string(b), -1) {
			if other, is := in[m[1]]; is {
				t.Errorf("%s is in %s and in %s", m[1], other, f)
			}
			in[m[1]] = f
		}
	}
}
