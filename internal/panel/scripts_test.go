package panel

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The page's scripts share one space for names: a function of one would silently take the place of another's.
func TestScriptNames(t *testing.T) {
	files, err := filepath.Glob("*.js")
	if err != nil || len(files) < 5 {
		t.Fatal(files, err)
	}
	first := regexp.MustCompile(`(?m)^(?:async )?(?:function|const|let|var|class)\*? +([\w$]+)`)
	more := regexp.MustCompile(`^(?:const|let|var) `)
	next := regexp.MustCompile(`^, *([\w$]+)`)
	said := regexp.MustCompile("'(?:[^'\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\n]|\\\\.)*\"|`[^`]*`")
	// names are those a line declares for the whole page, also the second and third of "let a = 1, b"
	names := func(src string) (out []string) {
		for _, at := range first.FindAllStringSubmatchIndex(src, -1) {
			out = append(out, src[at[2]:at[3]])
			if !more.MatchString(src[at[0]:]) {
				continue
			}
			deep := 0
			for i := at[3]; i < len(src); i++ {
				switch c := src[i]; {
				case strings.ContainsRune("([{", rune(c)):
					deep++
				case strings.ContainsRune(")]}", rune(c)):
					deep--
				}
				if deep < 0 || deep == 0 && (src[i] == ';' || src[i] == '\n') {
					break
				}
				if m := next.FindStringSubmatch(src[i:]); deep == 0 && m != nil {
					out = append(out, m[1])
				}
			}
		}
		return out
	}
	if got := names("let a = f(1, 2), b = {c: 1, d}, e\nfunction g() {}\n"); strings.Join(got, " ") != "a b e g" {
		t.Fatal(got)
	}
	in := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names(said.ReplaceAllString(string(b), "0")) {
			if other, is := in[n]; is {
				t.Errorf("%s is in %s and in %s", n, other, f)
			}
			in[n] = f
		}
	}
}
