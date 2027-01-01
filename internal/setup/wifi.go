package setup

import (
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Network is one that was seen.
type Network struct {
	Name   string `json:"name"`
	Signal int    `json:"signal"` // in dBm
	Lock   bool   `json:"lock"`   // it has a password
	SAE    bool   `json:"-"`      // and only the newest way to use it

	mhz int
}

// Choice is the network somebody wants it in.
type Choice struct {
	Name, Password string
	SAE            bool
}

// key is the other way to write a password: the 64 digits that are made from it.
var key = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// Good says what is wrong with a choice.
func (c Choice) Good() error {
	if c.Name == "" || len(c.Name) > 32 {
		return errors.New("That is no name for a network.")
	}
	if n := len(c.Password); n > 0 && (n < 8 || n > 63) && !key.MatchString(c.Password) || strings.IndexFunc(c.Password, func(r rune) bool { return r < ' ' }) >= 0 {
		return errors.New("A Wi-Fi password has 8 to 63 characters.")
	}
	return nil
}

// block is the choice as wpa_supplicant wants it. Names and keys are written as numbers, so that no character in them
// can be taken for something else.
func (c Choice) block() string {
	how := "key_mgmt=NONE"
	if c.Password != "" {
		how = "psk=" + strings.ToLower(c.Password)
		if !key.MatchString(c.Password) {
			k, _ := pbkdf2.Key(sha1.New, c.Password, []byte(c.Name), 4096, 32)
			how = "psk=" + hex.EncodeToString(k)
		}
		if c.SAE {
			how = "key_mgmt=SAE\n ieee80211w=2\n sae_password=\"" + c.Password + "\""
		}
	}
	return "network={\n ssid=" + hex.EncodeToString([]byte(c.Name)) + "\n scan_ssid=1\n " + how + "\n}\n"
}

const head = "ctrl_interface=/run/wpa_supplicant\n"

var blocks = regexp.MustCompile(`(?ms)^[ \t]*network=\{.*?^[ \t]*\}[ \t]*\n?`)

// in is whether a block of the file is for the network with this name.
func (c Choice) in(block string) bool {
	id := hex.EncodeToString([]byte(c.Name))
	for _, l := range strings.Split(block, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "ssid="); ok && (strings.EqualFold(v, id) || v == `"`+c.Name+`"`) {
			return true
		}
	}
	return false
}

// with is a file of networks with this one in it too, in place of an older one of the same name.
func with(file string, c Choice) string {
	if strings.TrimSpace(file) == "" {
		file = head
	}
	file = blocks.ReplaceAllStringFunc(file, func(b string) string {
		if c.in(b) {
			return ""
		}
		return b
	})
	if !strings.HasSuffix(file, "\n") {
		file += "\n"
	}
	return file + c.block()
}

// low has the 2.4 GHz band of every network be tried first, for a radio that joins on 5 GHz and then passes nothing.
// A network that is only there is still joined. Doing it twice changes nothing.
func low(file string) string {
	id := regexp.MustCompile(`(?m)^[ \t]*ssid=(.*?)[ \t]*$`)
	name := func(b string) string {
		if m := id.FindStringSubmatch(b); m != nil {
			return m[1]
		}
		return ""
	}
	has := map[string]bool{}
	for _, b := range blocks.FindAllString(file, -1) {
		if strings.Contains(b, "freq_list=") {
			has[name(b)] = true
		}
	}
	return blocks.ReplaceAllStringFunc(file, func(b string) string {
		if has[name(b)] {
			return b
		}
		first := strings.TrimRight(b, " \t\n}") + "\n priority=1\n freq_list=2412 2417 2422 2427 2432 2437 2442 2447 2452 2457 2462\n}\n"
		return first + b
	})
}

// seen reads what "iw dev <x> scan" prints: every name once, the strongest first. Those that want a user's name as
// well are left out, for there is no way to give one.
func seen(out string) (all []Network) {
	var n Network
	skip := false
	done := func() {
		if n.Name == "" || skip {
			return
		}
		for i, o := range all {
			if o.Name == n.Name {
				if n.Signal > o.Signal {
					all[i] = n
				}
				return
			}
		}
		all = append(all, n)
	}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(strings.TrimLeft(l, " \t*"), ":")
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(l, "BSS "):
			done()
			n, skip = Network{Signal: -100}, false
		case k == "freq":
			f, _ := strconv.ParseFloat(v, 64)
			n.mhz = int(f)
		case k == "signal":
			f, _ := strconv.ParseFloat(strings.TrimSuffix(v, " dBm"), 64)
			n.Signal = int(f)
		case k == "SSID":
			n.Name = plain(v)
		case k == "capability":
			n.Lock = n.Lock || strings.Contains(v, "Privacy")
		case k == "Authentication suites":
			n.Lock = true
			psk := strings.Contains(v, "PSK")
			n.SAE = strings.Contains(v, "SAE") && !psk
			skip = strings.Contains(v, "802.1X") && !psk
		}
	}
	done()
	slices.SortStableFunc(all, func(a, b Network) int { return b.Signal - a.Signal })
	return all
}

// plain is a name as iw writes it, with \x and two digits for what is no letter.
func plain(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b = append(b, byte(v))
				i += 3
				continue
			}
		}
		b = append(b, s[i])
	}
	if t := string(b); utf8.ValidString(t) && strings.IndexFunc(t, unicode.IsControl) < 0 {
		return t
	}
	return ""
}

// emptiest is the channel of the 2.4 GHz band with the least on it: every phone has that band.
func emptiest(near []Network) (mhz int) {
	best := 0.
	for _, f := range []int{2412, 2437, 2462} {
		sum := 0.
		for _, n := range near {
			if d := max(n.mhz-f, f-n.mhz); d < 25 {
				sum += float64(100+n.Signal) * float64(25-d) / 25
			}
		}
		if mhz == 0 || sum < best {
			mhz, best = f, sum
		}
	}
	return mhz
}

// own is the device's network as wpa_supplicant wants it. It has no password: a device without a screen could not
// tell anybody.
func own(name string, mhz int) string {
	if len(name) > 32 {
		name = strings.ToValidUTF8(name[:32], "")
	}
	return fmt.Sprintf("ap_scan=2\nnetwork={\n ssid=%s\n mode=2\n key_mgmt=NONE\n frequency=%d\n}\n", hex.EncodeToString([]byte(name)), mhz)
}

// refused is whether the network turned the password down, by what wpa_supplicant wrote.
func refused(log string) bool {
	return strings.Contains(log, "WRONG_KEY") || strings.Contains(log, "pre-shared key may be incorrect")
}

// why reads in the same what went wrong.
func why(log, name string) string {
	switch {
	case refused(log):
		return "The password for “" + name + "” was not right."
	case strings.Contains(log, "CTRL-EVENT-CONNECTED"):
		return "“" + name + "” let it in, but gave it no address."
	case !strings.Contains(log, "Trying to associate"):
		return "“" + name + "” was not in reach."
	}
	return ""
}
