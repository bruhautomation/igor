// Command igorstart does what a shell script cannot while a device starts. It is part of the start-up system,
// and small.
//
//	igorstart bootimage [flags] <out>      puts a kernel and a start-up system into the image a bootloader starts
//	igorstart kernel <image> <out>         takes the kernel out of such an image
//	igorstart without <image> <property>   takes a property out of the device tree in one that is in its place
//	igorstart tuning <image> <board> <out>  takes the tuning of an Echo Show 8's speaker out of its maker's software
//	igorstart radio <folder>               wakes the Wi-Fi of a chip that has it inside, and stays for as long as it is used
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("igorstart: ")
	if len(os.Args) < 3 {
		log.Fatal("bootimage, kernel, without, tuning, radio or ring, see the source")
	}
	switch what := os.Args[1]; what {
	case "kernel":
		if len(os.Args) != 4 {
			log.Fatal("kernel <image> <out>")
		}
		b, err := read(os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(os.Args[3], b.kernel, 0o600); err != nil {
			log.Fatal(err)
		}
	case "without":
		if len(os.Args) != 4 {
			log.Fatal("without <image> <property>")
		}
		n, err := takeOut(os.Args[2], os.Args[3])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(n)
	case "tuning":
		if len(os.Args) != 5 {
			log.Fatal("tuning <image> <board> <out>")
		}
		if err := writeTuning(os.Args[2], os.Args[3], os.Args[4]); err != nil {
			log.Fatal(err)
		}
	case "bootimage":
		f := flag.NewFlagSet(what, flag.ExitOnError)
		like := f.String("like", "", "an image or partition this bootloader starts: where things go in memory is taken from it")
		kernel := f.String("kernel", "", "the kernel; without it the one in -like")
		initrd := f.String("initrd", "", "the start-up system")
		cmdline := f.String("cmdline", "", "what the kernel is told")
		most := f.Int("most", 16<<20, "the size of the partition")
		var adds, without list
		f.Var(&adds, "add", "path=file: one more file for the start-up system, of this unit's own; may be repeated")
		f.Var(&without, "without", "a property to take out of the kernel's device tree, where it is there; may be repeated")
		f.Parse(os.Args[2:])
		if f.NArg() != 1 || *like == "" || *initrd == "" {
			log.Fatal("bootimage -like <image> -initrd <file> [-kernel <file>] [-add path=file] [-without <property>] -cmdline <text> <out>")
		}
		if err := build(*like, *kernel, *initrd, *cmdline, adds, without, *most, f.Arg(0)); err != nil {
			log.Fatal(err)
		}
	case "radio":
		if err := radio(os.Args[2]); err != nil {
			log.Fatal(err)
		}
	case "ring":
		if err := showRing(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatal("no such thing: " + what)
	}
}

type list []string

func (l *list) String() string     { return strings.Join(*l, " ") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }
