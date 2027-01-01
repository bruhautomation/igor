package linux

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOthers(t *testing.T) {
	root := t.TempDir()
	put := func(p, v string) {
		p = filepath.Join(root, p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	zone := func(n, kind, v string) {
		put("sys/class/thermal/thermal_zone"+n+"/type", kind)
		put("sys/class/thermal/thermal_zone"+n+"/temp", v)
	}
	zone("0", "cpu0-1-thermal", "41000")
	zone("1", "chip-thermal", "37500")
	zone("2", "gone", "-127000")
	zone("3", "dull", "30000")
	at := "sys/bus/iio/devices/iio:device0/"
	put(at+"name", "it")
	put(at+"in_proximity0_raw", "12")
	put(at+"in_accel_scale", "1")
	put(at+"in_temp_raw", "100")
	put(at+"in_temp_offset", "20")
	put(at+"in_temp_scale", "250")
	for _, a := range []string{"x", "y", "z"} {
		put(at+"in_anglvel_"+a+"_raw", "0")
	}
	put(at+"in_anglvel_scale", ".001")
	if near := OpenNear(root); near == nil {
		t.Error("the proximity sensor was not found")
	} else if v, ok := near(); v != 12 || !ok {
		t.Errorf("proximity is %v, %v", v, ok)
	}
	if OpenNear(t.TempDir()) != nil {
		t.Error("a proximity sensor where there is none")
	}
	got := map[string]string{}
	for _, s := range Others(root, map[string]string{"chip": "Power chip", "dull": "-"})() {
		got[s.Name] = s.Say
	}
	want := map[string]string{"Processor 0-1": "41 °C", "Power chip": "38 °C", "Motion sensor temperature": "30 °C", "Turning": "Still"}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s is %q, not %q", k, got[k], v)
		}
	}
}
