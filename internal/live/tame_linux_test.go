package live

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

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
