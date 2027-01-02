package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// What is taken from a file of the installer, igor-<device>.tar.gz. It holds the very same system, so one that was built
// and published already becomes an update without building it once more.
var ofInstaller = regexp.MustCompile(`^(system\.img\.gz|system\.img\.sum|initrd|kernel|os|device\.env|sums)$`)

// unpack puts the parts of an Igor OS into a folder, each checked against the sums that came with them.
func unpack(from, to string) (device, version string, parts []string, err error) {
	f, err := os.Open(from)
	if err != nil {
		return "", "", nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return "", "", nil, err
	}
	is := map[string]string{} // what each adds up to
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", "", nil, err
		}
		n := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag != tar.TypeReg || !ofInstaller.MatchString(n) {
			continue
		}
		if is[n] != "" {
			return "", "", nil, fmt.Errorf("%s is in it twice", n)
		}
		if is[n], err = save(filepath.Join(to, n), t); err != nil {
			return "", "", nil, err
		}
	}
	sums, err := os.ReadFile(filepath.Join(to, "sums"))
	if err != nil {
		return "", "", nil, errors.New("this is not a file of the installer")
	}
	for l := range strings.Lines(string(sums)) {
		if w := strings.Fields(l); len(w) == 2 && ofInstaller.MatchString(w[1]) {
			if is[w[1]] != w[0] {
				return "", "", nil, fmt.Errorf("%s is missing or damaged", w[1])
			}
			delete(is, w[1])
		}
	}
	delete(is, "sums")
	for n := range is {
		return "", "", nil, fmt.Errorf("nothing says what %s adds up to", n)
	}
	b, err := os.ReadFile(filepath.Join(to, "os"))
	if err != nil {
		return "", "", nil, errors.New("it is from before Igor OS 1")
	}
	version = strings.TrimSpace(string(b))
	env, err := os.ReadFile(filepath.Join(to, "device.env"))
	if err != nil {
		return "", "", nil, err
	}
	for s := bufio.NewScanner(strings.NewReader(string(env))); s.Scan(); {
		if d, ok := strings.CutPrefix(s.Text(), "DEVICE="); ok {
			device = d
		}
	}
	if device == "" {
		return "", "", nil, errors.New("it does not say which device it is for")
	}
	g, err := os.Open(filepath.Join(to, "system.img.gz"))
	if err != nil {
		return "", "", nil, err
	}
	defer g.Close()
	u, err := gzip.NewReader(g)
	if err != nil {
		return "", "", nil, err
	}
	sum, err := save(filepath.Join(to, "system.img"), u)
	if err != nil {
		return "", "", nil, err
	}
	if b, err := os.ReadFile(filepath.Join(to, "system.img.sum")); err != nil || !strings.HasPrefix(string(b), sum) {
		return "", "", nil, errors.New("the system in it is damaged")
	}
	parts = []string{"system.img", "initrd"}
	if _, err := os.Stat(filepath.Join(to, "initrd")); err != nil {
		return "", "", nil, errors.New("it has no start-up system")
	}
	if _, err := os.Stat(filepath.Join(to, "kernel")); err == nil {
		parts = append(parts, "kernel")
	}
	return device, version, parts, nil
}

func save(at string, r io.Reader) (string, error) {
	f, err := os.Create(at)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), f.Close()
}
