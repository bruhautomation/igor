package live

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// What is fetched through this device is the stream, and nothing else its server has.
func TestThrough(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Host+r.URL.String()) }))
	defer s.Close()
	at, end, err := through(s.URL + "/api/hls/token/master.m3u8?a=1")
	if err != nil {
		t.Fatal(err)
	}
	get := func(u string) string {
		r, err := http.Get(u)
		if err != nil {
			return "none"
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	host := strings.TrimPrefix(s.URL, "http://")
	base := strings.TrimSuffix(at, "master.m3u8?a=1")
	for u, want := range map[string]string{at: host + "/api/hls/token/master.m3u8?a=1", base + "segment/2.m4s": host + "/api/hls/token/segment/2.m4s"} {
		if got := get(u); got != want {
			t.Errorf("%s gives %q", u, got)
		}
	}
	for _, u := range []string{strings.Replace(base, "token/", "other/x", 1), base + "%2e%2e/%2e%2e/states", strings.Split(base, "/api")[0] + "/api/states"} {
		if got := get(u); strings.Contains(got, host) {
			t.Errorf("%s gives %q", u, got)
		}
	}
	end()
	if get(at) != "none" {
		t.Error("it stays open")
	}
}

// The stream may also be right at the top of its server.
func TestThroughTop(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "yes") }))
	defer s.Close()
	at, end, err := through(s.URL + "/master.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	r, err := http.Get(at)
	if err != nil || r.StatusCode != 200 {
		t.Fatal(r, err)
	}
	r.Body.Close()
}

func TestTame(t *testing.T) {
	c := exec.Command("sleep", "5")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	tame(c.Process.Pid, false)
	at := "/proc/" + strconv.Itoa(c.Process.Pid)
	b, err := os.ReadFile(at + "/limits")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Max address space         671088640", "Max core file size        0", "Max file size             0"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %q in\n%s", want, b)
		}
	}
	if b, _ := os.ReadFile(at + "/oom_score_adj"); strings.TrimSpace(string(b)) != "1000" {
		t.Errorf("it is not the first to go: %s", b)
	}
	if b, _ := os.ReadFile(at + "/stat"); len(strings.Fields(string(b))) < 19 || strings.Fields(string(b))[18] != "5" {
		t.Errorf("it does not stand back: %s", b)
	}
}
