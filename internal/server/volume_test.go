package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseVolume(t *testing.T) {
	js := []byte(`[{"stream":"call","volume":15,"max_volume":15},{"stream":"music","volume":6,"max_volume":15}]`)
	if v, err := parseTermuxMusic(js); err != nil || v != 40 {
		t.Errorf("termux = %d, %v; quer 40", v, err)
	}
	if v, err := parseWpctl([]byte("Volume: 0.23\n")); err != nil || v != 23 {
		t.Errorf("wpctl = %d, %v; quer 23", v, err)
	}
	cases := []struct {
		arg string
		cur int
		out int
		ok  bool
	}{{"75", 10, 75, true}, {"+", 95, 100, true}, {"-", 5, 0, true}, {"101", 0, 0, false}, {"alto", 0, 0, false}}
	for _, c := range cases {
		if got, ok := parseVolumeArg(c.arg, c.cur); got != c.out || ok != c.ok {
			t.Errorf("parseVolumeArg(%q,%d) = %d,%v", c.arg, c.cur, got, ok)
		}
	}
}

// fakeTermuxVolume instala um `termux-volume` falso que reporta o volume
// atual (cur, em % do stream music) e registra cada ajuste em $FAKE_TERMUX_LOG.
func fakeTermuxVolume(t *testing.T, cur int) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "set.log")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"music\" ]; then echo \"$*\" >> \"$FAKE_TERMUX_LOG\"; exit 0; fi\n" +
		fmt.Sprintf("echo '[{\"stream\":\"music\",\"volume\":%d,\"max_volume\":100}]'\n", cur)
	if err := os.WriteFile(filepath.Join(dir, "termux-volume"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TERMUX_LOG", log)
	return log
}

func TestEnsureSpeakVolumeSobeParaMinimo(t *testing.T) {
	log := fakeTermuxVolume(t, 30)
	ensureSpeakVolume(80)
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("nenhum ajuste de volume registrado: %v", err)
	}
	if !strings.Contains(string(data), "music 80") {
		t.Errorf("ajustes = %q; quero \"music 80\" (30%% -> 80%%)", string(data))
	}
}

func TestEnsureSpeakVolumeNaoBaixaVolume(t *testing.T) {
	log := fakeTermuxVolume(t, 90)
	ensureSpeakVolume(80)
	if data, err := os.ReadFile(log); err == nil && strings.Contains(string(data), "music") {
		t.Errorf("volume acima do mínimo não deveria ser ajustado: %q", string(data))
	}
}
