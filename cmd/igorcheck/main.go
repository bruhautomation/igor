// Command igorcheck says what is wrong with device folders before they are used or shared:
// igorcheck devices/*. It never prints what looks private, only where it is. igorcheck -ring devices/<one> says in one
// line what igorstart ring wants to know of its lights, and nothing when they are of another kind.
package main

import (
	"fmt"
	"os"
	"sort"

	"github.com/bruhautomation/openigor/internal/profile"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-ring" {
		f, err := profile.Read(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(ring(f.Lights))
		return
	}
	bad := false
	for _, p := range os.Args[1:] {
		f, err := profile.Read(p)
		if err != nil {
			fmt.Printf("%s: %v\n", p, err)
		}
		found, errs := leaks(p)
		if errs != nil {
			fmt.Printf("%s: %v\n", p, errs)
		}
		for _, l := range found {
			fmt.Printf("%s/%s\n", p, l)
		}
		if err != nil || errs != nil || len(found) > 0 {
			bad = true
			continue
		}
		fmt.Printf("%s: %s %s is fine (%s)\n", p, f.Maker, f.Name, f.Status)
	}
	if bad {
		os.Exit(1)
	}
}

// ring is a strip of lights as words: the shell that hands them on splits them at the spaces.
func ring(l profile.Lights) string {
	if l.Driver != "strip" {
		return ""
	}
	order := l.Order
	if order == "" {
		order = "rgb"
	}
	var first []string
	for k, v := range l.First {
		first = append(first, " "+k+"="+v)
	}
	sort.Strings(first)
	s := fmt.Sprintf("%s %d %d %t %s", l.Path, l.Count, l.Front, l.Back, order)
	for _, f := range first {
		s += f
	}
	return s
}
