//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRadioParts(t *testing.T) {
	d := t.TempDir()
	if _, err := parts(d); err == nil {
		t.Error("an empty folder will do")
	}
	for i, f := range []string{"b_1_1_hdr.bin", "a_1_0_hdr.bin", "WIFI_RAM", "x.cfg"} {
		b := make([]byte, 40)
		b[24], b[25], b[26], b[27] = 0x21+byte(i), 5, 0, byte(6+i)
		os.WriteFile(filepath.Join(d, f), b, 0o600)
	}
	p, err := parts(d)
	if err != nil || len(p) != 2 {
		t.Fatal(p, err)
	}
	if p[0].Order != 2 || p[1].Order != 1 || p[0].Where != [4]byte{0, 5, 0, 7} || string(p[1].Path[:len(d)+14]) != d+"/b_1_1_hdr.bin" {
		t.Errorf("%v", p)
	}
	if len(p[0].bytes()) != 264 {
		t.Error("not the size the driver expects")
	}
}

// Newer radios want more files, each for one of their jobs, and all of them by name alone.
func TestRadioRoms(t *testing.T) {
	d := t.TempDir()
	for i, f := range []string{"soc1_0_patch_mcu_1_1_hdr.bin", "soc1_0_ram_bt_1_1_hdr.bin", "soc1_0_ram_mcu_1_1_hdr.bin", "soc1_0_ram_wifi_1_1_hdr.bin"} {
		b := make([]byte, 40)
		b[24], b[25], b[26], b[27], b[28] = byte(i), 2, 3, 0xf0, 9
		os.WriteFile(filepath.Join(d, f), b, 0o600)
	}
	p, err := parts(d)
	if err != nil || len(p) != 1 || p[0].Order != 1 || !strings.HasPrefix(string(p[0].Path[:]), "soc1_0_patch_mcu_1_1_hdr.bin\x00") {
		t.Fatal(p, err)
	}
	r, err := roms(d)
	if err != nil || len(r) != 3 {
		t.Fatal(r, err)
	}
	for i, job := range []uint32{0, 4, 3} {
		if r[i].Order != job || r[i].Where != [4]byte{0, 2, 3, 0xf0} || !strings.HasPrefix(string(r[i].Path[:]), "soc1_0_ram_") {
			t.Errorf("%v", r[i])
		}
	}
	os.WriteFile(filepath.Join(d, "soc1_0_ram_bt_1_1_hdr.bin"), make([]byte, 9), 0o600)
	if _, err := roms(d); err == nil {
		t.Error("half a file will do")
	}
}

func TestRadioModules(t *testing.T) {
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "modules"), 0o700)
	for _, f := range []string{"bt_drv.ko", "wlan_drv_gen4m.ko", "wmt_chrdev_wifi.ko", "wmt_drv.ko", "met.ko"} {
		os.WriteFile(filepath.Join(d, "modules", f), nil, 0o600)
	}
	first, rest := modules(d)
	var got []string
	for _, f := range append(first, rest...) {
		got = append(got, filepath.Base(f))
	}
	if len(first) != 1 || strings.Join(got, " ") != "wmt_drv.ko wmt_chrdev_wifi.ko wlan_drv_gen4m.ko bt_drv.ko" {
		t.Error(got)
	}
	if first, rest := modules(t.TempDir()); len(first)+len(rest) > 0 {
		t.Error(first, rest)
	}
}

type fussy struct{ want, tries int }

func (f *fussy) Write(b []byte) (int, error) {
	if f.tries++; len(b) != f.want {
		return 0, errors.New("another length")
	}
	return len(b), nil
}

func TestCalibration(t *testing.T) {
	f := &fussy{want: 12 + 510}
	if err := calibrate(f, make([]byte, 512)); err != nil || f.tries != 3 {
		t.Error(err, f.tries)
	}
	if calibrate(&fussy{want: 5}, make([]byte, 512)) == nil {
		t.Error("nobody took it, and nobody said so")
	}
}

func TestDriverNumber(t *testing.T) {
	const list = "Character devices:\n  1 mem\n154 wmtdetect\n190 mtk_stp_wmt\n\nBlock devices:\n"
	if n, ok := number(list, "wmtdetect"); !ok || n != 154 {
		t.Error(n, ok)
	}
	if n, ok := number(list, "WMTdetect"); !ok || n != 154 {
		t.Error("the case matters", n, ok)
	}
	if _, ok := number(list, "wmt"); ok {
		t.Error("half a name will do")
	}
}

func TestRequestNumbers(t *testing.T) {
	if n := numbers(tellRom, 4); len(n) != 1 || n[0] != 0x4004a01f {
		t.Errorf("%#x", n)
	}
	if n := numbers(tellRom, 8); len(n) != 2 || n[0] != 0x4004a01f || n[1] != 0x4008a01f {
		t.Errorf("%#x", n)
	}
}
