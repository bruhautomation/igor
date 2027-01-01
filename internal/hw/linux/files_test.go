package linux

import (
	"math"
	"os"
	"testing"
)

// Sensors whose drivers print hexadecimal numbers to a file of their own.
func TestSensorFiles(t *testing.T) {
	p := t.TempDir() + "/x"
	put := func(s string) { _ = os.WriteFile(p, []byte(s), 0o600) }
	put("0x001F\n")
	if v, err := OpenLightFile(p).Lux(); v != 31 || err != nil {
		t.Error("light", v, err)
	}
	if v, ok := OpenNearFile(p)(); v != 31 || !ok {
		t.Error("near", v, ok)
	}
	put("12.5\n")
	if v, err := OpenLightFile(p).Lux(); v != 12.5 || err != nil {
		t.Error("a plain number", v, err)
	}
	m := OpenMotionFile(p, 9807, "x", "y")
	put("0192 00e5 2566 0000\n") // on its back
	if z, ok := m.Facing(); !ok || math.Abs(z-.976) > .001 {
		t.Error("facing", z, ok)
	}
	if _, ok := m.Held(); ok {
		t.Error("held, on its back")
	}
	put("0000 ffffd9b1 0010 0000\n") // on its head
	if a, ok := m.Held(); !ok || a != 180 {
		t.Error("on its head", a, ok)
	}
	for _, s := range []string{"0000 0000 0000 0000\n", "", "x y z"} {
		put(s)
		if _, ok := m.Facing(); ok {
			t.Errorf("%q was taken for a position", s)
		}
	}
	if _, ok := OpenNearFile(p + "none")(); ok {
		t.Error("a file that is not there")
	}
}

// A kernel that leaves the counting to the maker's program, and lists a gauge that is not there.
func TestBatteryWithoutItsProgram(t *testing.T) {
	was := supplies
	supplies = t.TempDir()
	defer func() { supplies = was }()
	put := func(name, what, s string) {
		_ = os.MkdirAll(supplies+"/"+name, 0o700)
		_ = os.WriteFile(supplies+"/"+name+"/"+what, []byte(s+"\n"), 0o600)
	}
	for k, v := range map[string]string{"type": "Battery", "status": "Charging", "capacity": "0", "voltage_now": "4155000", "temp": "260"} {
		put("battery", k, v)
	}
	for k, v := range map[string]string{"type": "Battery", "voltage_now": "-99", "temp": "-99"} {
		put("gauge", k, v)
	}
	p := OpenPower(3.4, 4.35)
	if b, err := p.Battery(); err != nil || b.Volts != 4.155 || b.Celsius != 26 || b.Percent != 79 || !b.Charging {
		t.Errorf("%+v %v", b, err)
	}
	put("battery", "voltage_now", "3420000") // this one is empty
	if b, _ := p.Battery(); b.Percent != 0 {
		t.Errorf("empty: %+v", b)
	}
	put("battery", "capacity", "57")
	if b, _ := p.Battery(); b.Percent != 57 {
		t.Errorf("the kernel's own number: %+v", b)
	}
}
