package server

import "testing"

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
