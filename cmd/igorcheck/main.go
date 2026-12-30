// Command igorcheck says what is wrong with device folders before they are used or shared:
// igorcheck devices/*. It never prints what looks private, only where it is.
package main

import (
	"fmt"
	"os"

	"github.com/bruhautomation/openigor/internal/profile"
)

func main() {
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
