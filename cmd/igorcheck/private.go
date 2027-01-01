package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// What must not be in a folder that is shared. A finding never repeats what was found.
var private = []struct {
	what string
	is   *regexp.Regexp
}{
	{"a hardware address", regexp.MustCompile(`(?i)\b[0-9a-f]{2}(:[0-9a-f]{2}){5}\b`)},
	{"an address in somebody's network", regexp.MustCompile(`\b(10|11|192\.168|172\.(1[6-9]|2\d|3[01]))(\.\d{1,3}){2,3}\b`)},
	{"an e-mail address", regexp.MustCompile(`(?i)\b[a-z0-9._%+-]+@[a-z0-9-]+\.[a-z]{2,}\b`)},
	{"a network's name or password", regexp.MustCompile(`(?i)\b(ssid|psk|passphrase|wpa_passphrase)\b"?\s*[=:]\s*"?[^\s"<$]{3,}`)},
	{"a password or key", regexp.MustCompile(`(?i)\b(password|secret|token|api[_-]?key)\b"?\s*[=:]\s*"?[A-Za-z0-9+/_.-]{12,}`)},
	{"a sign-in token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
	{"a serial number", regexp.MustCompile(`(?i)\b(serial|serialno|serial number|s/n)\b"?\s*[=:]\s*"?[A-Z0-9]*\d[A-Z0-9]{5,}`)},
	{"a person's folder", regexp.MustCompile(`(?i)(/home/|/Users/|\\Users\\)[a-z][a-z0-9._-]+`)},
}

// These numbers are made up on purpose, or belong to everybody.
var public = regexp.MustCompile(`(?i)\b(00:00:00:00:00:00|ff:ff:ff:ff:ff:ff|02:00:00:00:00:0\d|192\.0\.2\.\d+|\S+@example\.(com|org))\b`)

// Kinds of files that are the maker's, or one unit's.
var foreign = regexp.MustCompile(`(?i)\.(img|bin|apk|ota|zip|gz|tgz|xz|7z|mbn|elf|so|ko|ttf|tflite|pem|key|p12)$|(^|[/_-])(nv|calibration|persist|wifi-pass)[^/]*$`)

const largest = 2 << 20

// leaks looks through a folder for what is private or somebody else's.
func leaks(dir string) (found []string, err error) {
	err = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		name, _ := filepath.Rel(dir, p)
		name = filepath.ToSlash(name)
		if foreign.MatchString(name) {
			found = append(found, name+": files of this kind are the maker's or one unit's, say where to get it instead")
			return nil
		}
		if i, err := e.Info(); err == nil && i.Size() > largest {
			found = append(found, fmt.Sprintf("%s: %d KB is too large", name, i.Size()>>10))
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if x := strings.ToLower(filepath.Ext(p)); x == ".jpg" || x == ".jpeg" || x == ".png" || x == ".webp" {
			if bytes.Contains(b, []byte("Exif\x00")) || bytes.Contains(b, []byte("eXIf")) {
				found = append(found, name+": the picture carries hidden details, such as where it was taken")
			}
			return nil
		}
		if bytes.IndexByte(b, 0) >= 0 {
			found = append(found, name+": a program or data file does not belong here")
			return nil
		}
		s := bufio.NewScanner(bytes.NewReader(b))
		s.Buffer(nil, largest+1)
		for n := 1; s.Scan(); n++ {
			line := public.ReplaceAllString(s.Text(), "")
			for _, k := range private {
				if k.what == "an e-mail address" && strings.HasSuffix(name, ".patch") {
					continue // the authors of the code that is changed, whose names have to stay
				}
				if k.is.MatchString(line) {
					found = append(found, fmt.Sprintf("%s, line %d: it looks like %s", name, n, k.what))
				}
			}
		}
		return s.Err()
	})
	return found, err
}
