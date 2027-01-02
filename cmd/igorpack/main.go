// Command igorpack makes the parcels devices are updated with over Wi-Fi, see internal/update.
//
//	igorpack -new-key <file>                                   a signing key; prints its public half
//	igorpack -program <processor> -version x.y.z -out f.igor name=file...
//	igorpack -system <device> -key <file> -version x.y.z -out f.igor name=file...
//	igorpack -from igor-<device>.tar.gz -key <file> [-for update.pub] -out <folder>    the same, from what the installer puts on
//	igorpack -about f.igor                                     prints its kind, device or processor, and version
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/bruhautomation/igor/internal/update"
)

func main() {
	log.SetFlags(0)
	make := flag.String("new-key", "", "write a new signing key to this file")
	program := flag.String("program", "", "a program parcel, for this processor (arm, arm64, amd64)")
	system := flag.String("system", "", "a system parcel, for this device")
	key := flag.String("key", "", "the file with the signing key")
	version := flag.String("version", "", "")
	out := flag.String("out", "", "")
	from := flag.String("from", "", "a system parcel, from this file of the installer")
	public := flag.String("for", "", "with -from: the file with the public half that devices have; any other key is refused")
	about := flag.String("about", "", "say what this parcel is")
	flag.Parse()
	if *make != "" {
		pub, k, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			log.Fatal(err)
		}
		f, err := os.OpenFile(*make, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never over one that is there
		if err != nil {
			log.Fatal(err)
		}
		if _, err = f.WriteString(base64.StdEncoding.EncodeToString(k.Seed()) + "\n"); err == nil {
			err = f.Close()
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}
	if *about != "" {
		f, err := os.Open(*about)
		if err != nil {
			log.Fatal(err)
		}
		m, err := update.Look(f)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(m.Kind, m.Device+m.Arch, m.Version)
		return
	}
	m, files, order := update.Manifest{Kind: update.Program, Arch: *program, Version: *version}, map[string]string{}, []string(nil)
	var sign ed25519.PrivateKey
	said := ""
	if *from != "" {
		t, err := os.MkdirTemp("", "igorpack")
		if err != nil {
			log.Fatal(err)
		}
		defer os.RemoveAll(t)
		d, v, parts, err := unpack(*from, t)
		if err != nil {
			os.RemoveAll(t)
			log.Fatalf("%s: %v", *from, err)
		}
		*system, m.Version = d, v
		for _, n := range parts {
			files[n], order = filepath.Join(t, n), append(order, n)
		}
		*out = filepath.Join(*out, "igor-os-"+d+"-"+update.OSName(v)+".igor")
		said = fmt.Sprintln(d, v, *out)
	}
	if *system != "" {
		m.Kind, m.Device, m.Arch = update.System, *system, ""
		b, err := os.ReadFile(*key)
		if err != nil {
			log.Fatal(err)
		}
		seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(seed) != ed25519.SeedSize {
			log.Fatal("that file is no signing key")
		}
		sign = ed25519.NewKeyFromSeed(seed)
		if *public != "" {
			if k, err := update.PublicKey(*public); err != nil || !k.Equal(sign.Public()) {
				log.Fatal("devices would not take what this key signs: it is another one than they know")
			}
		}
	}
	for _, a := range flag.Args() {
		n, f, ok := strings.Cut(a, "=")
		if !ok {
			log.Fatalf("%s should be name=file", a)
		}
		files[n], order = f, append(order, n)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err = update.Write(f, m, files, order, sign); err == nil {
		err = f.Close()
	}
	if err != nil {
		os.Remove(*out)
		log.Fatal(err)
	}
	fmt.Print(said)
}
