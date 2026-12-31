//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRadioParts(t *testing.T) {
	d := t.TempDir()
	if _, err := parts(d); err == nil {
		t.Error("an empty folder will do")
	}
	for i, f := range []string{"b_1_1_hdr.bin", "a_1_0_hdr.bin", "WIFI_RAM", "x.cfg"} {
		b := make([]byte, 40)
		b[24], b[25], b[26], b[27] = 9, 9, 0, byte(6+i)
		os.WriteFile(filepath.Join(d, f), b, 0o600)
	}
	p, err := parts(d)
	if err != nil || len(p) != 2 {
		t.Fatal(p, err)
	}
	if p[0].Order != 2 || p[1].Order != 1 || p[0].Where != [4]byte{0, 0, 0, 7} || string(p[1].Path[:len(d)+14]) != d+"/b_1_1_hdr.bin" {
		t.Errorf("%v", p)
	}
	if len(p[0].bytes()) != 264 {
		t.Error("not the size the driver expects")
	}
}

func TestDriverNumber(t *testing.T) {
	const list = "Character devices:\n  1 mem\n154 wmtdetect\n190 mtk_stp_wmt\n\nBlock devices:\n"
	if n, ok := number(list, "wmtdetect"); !ok || n != 154 {
		t.Error(n, ok)
	}
	if _, ok := number(list, "wmt"); ok {
		t.Error("half a name will do")
	}
}
