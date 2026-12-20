package telegram

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Use: /fale &lt;texto&gt;", "Use: /fale"},
		{"<b>EVA</b> e <i>Mara</i>", "EVA e Mara"},
		{"a &amp; b &quot;c&quot;", `a & b "c"`},
		{"linha1<br>linha2<br/>linha3", "linha1\nlinha2\nlinha3"},
		{"<p>um</p><p>dois</p>", "um\ndois"},
		{"**negrito** e __outro__", "negrito e outro"},
		{"use `ls -la` aqui", "use ls -la aqui"},
		{"# Título\n## Sub\ntexto", "Título\nSub\ntexto"},
		{"veja [site](https://a.com/x)", "veja site (https://a.com/x)"},
		{"```go\nfmt.Println(1)\n```", "fmt.Println(1)"},
		{"* item\n* outro", "- item\n- outro"},
		{"a < b e c > d", "a < b e c > d"},
		{"---\ntexto", "texto"},
		{"1\n\n\n\n2", "1\n\n2"},
		{"&lt;b&gt;x&lt;/b&gt;", "x"},
		{"", ""},
	}
	for _, c := range cases {
		if got := SanitizeText(c.in); got != c.want {
			t.Errorf("SanitizeText(%q) = %q; quer %q", c.in, got, c.want)
		}
	}
}

func TestSanitizeSemHTML(t *testing.T) {
	out := SanitizeText("<b>x</b> &lt;i&gt; **y** [a](http://b)")
	for _, bad := range []string{"<b>", "</b>", "&lt;", "&gt;", "**", "]("} {
		if strings.Contains(out, bad) {
			t.Errorf("saída %q contém %q", out, bad)
		}
	}
}

func TestTextosFixosSemHTML(t *testing.T) {
	h := NewCommandHandler(nil, []int64{1}, nil, nil)
	for _, in := range []string{"/start", "/fale", "/status", "/xyz"} {
		got := h.Handle(1, 1, in)
		if strings.ContainsAny(got, "<>") || strings.Contains(got, "&lt;") || strings.Contains(got, "&gt;") {
			t.Errorf("Handle(%q) tem HTML/marcador: %q", in, got)
		}
		if SanitizeText(got) != strings.TrimSpace(got) {
			t.Errorf("Handle(%q) muda ao sanear: %q", in, got)
		}
	}
	if got := h.Handle(1, 1, "/fale"); got != "Use: /fale seu texto" {
		t.Errorf("/fale vazio = %q", got)
	}
}

func TestSplitMessage(t *testing.T) {
	long := strings.Repeat("áéí linha de teste\n", 600)
	parts := splitMessage(long, maxMessageRunes)
	if len(parts) < 2 {
		t.Fatalf("esperava várias partes, veio %d", len(parts))
	}
	for _, p := range parts {
		if n := utf8.RuneCountInString(p); n > maxMessageRunes || !utf8.ValidString(p) {
			t.Errorf("parte inválida: %d runes", n)
		}
	}
	if got := strings.Join(parts, ""); strings.ReplaceAll(got, "\n", "") != strings.ReplaceAll(long, "\n", "") {
		t.Error("conteúdo perdido ao dividir")
	}
	if p := splitMessage("curto", maxMessageRunes); len(p) != 1 || p[0] != "curto" {
		t.Errorf("curto = %v", p)
	}
	noBreak := strings.Repeat("x", 10000)
	for _, p := range splitMessage(noBreak, maxMessageRunes) {
		if utf8.RuneCountInString(p) > maxMessageRunes {
			t.Error("parte sem quebra excedeu limite")
		}
	}
}
