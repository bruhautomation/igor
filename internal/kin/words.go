package kin

import (
	"regexp"
	"strings"
)

var (
	calls    = regexp.MustCompile(`^(?:please |can you |could you )?(?:call|intercom|buzz|ring|talk to|speak to|connect me (?:to|with)|open (?:the |an )?intercom (?:to|with|in)) (.+)$`)
	bare     = regexp.MustCompile(`^(?:please )?(?:start |open |use )?(?:the |an )?intercom$`)
	everyone = regexp.MustCompile(`^(?:everyone|everybody|all rooms|every room|the (?:whole )?house|all devices|every device)$`)
	numbers  = strings.NewReplacer(" one", " 1", " two", " 2", " three", " 3", " four", " 4", " five", " 5", " six", " 6")
)

func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(".,!?’'\"-", r) {
			return -1
		}
		return r
	}, strings.ToLower(s))
	return numbers.Replace(strings.Join(strings.Fields(s), " "))
}

// Asked says whether a sentence is for the intercom: whom to call, "everyone", or "" for the usual one.
// A name that is none of the devices' or rooms' is not: Home Assistant may know what to do with it.
func (k *Kin) Asked(text string) (who string, is bool) {
	t := plain(text)
	if bare.MatchString(t) {
		return "", true
	}
	m := calls.FindStringSubmatch(t)
	if m == nil {
		return "", false
	}
	if everyone.MatchString(m[1]) {
		return "everyone", true
	}
	want := strings.TrimSuffix(m[1], " please")
	for _, cut := range []string{"the ", "my ", "our "} {
		want = strings.TrimPrefix(want, cut)
	}
	for _, by := range []func(Peer) string{func(p Peer) string { return p.Name }, func(p Peer) string { return p.Room }} {
		for _, p := range k.Peers() {
			if n := plain(by(p)); p.Speaker && n != "" && (n == want || n == want+" room" || n+" room" == want) {
				return p.ID, true
			}
		}
	}
	return "", false
}
