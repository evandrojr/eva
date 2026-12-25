package help

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		in    string
		level Level
		msg   string
	}{
		{"Socorro!", LevelEmergency, ""},
		{"eu caí", LevelEmergency, ""},
		{"Caí no banheiro", LevelEmergency, ""},
		{"cai", LevelEmergency, ""},
		{"acabei de cair", LevelEmergency, ""},
		{"estou passando mal", LevelEmergency, ""},
		{"Estou com dor no peito", LevelEmergency, ""},
		{"não consigo levantar", LevelEmergency, ""},
		{"Oi Eva, socorro", LevelEmergency, ""},
		{"fala com meu filho que caí", LevelEmergency, ""}, // emergência vence recado
		{"me liga", LevelAjuda, ""},
		{"Preciso de ajuda", LevelAjuda, ""},
		{"eu não estou bem", LevelAjuda, ""},
		{"não tô bem", LevelAjuda, ""},
		{"Eva, me ajuda!", LevelAjuda, ""},
		{"me ajuda por favor", LevelAjuda, ""},
		{"Oi Eva, ajuda", LevelAjuda, ""},
		{"me ajudem", LevelAjuda, ""},
		{"chama o SAMU", LevelEmergency, ""},
		{"Eva, caí e não consigo levantar", LevelEmergency, ""},
		// transcrições reais do whisper base no A56 para "Eva, socorro"/"emergência"
		{"Eva, sou curva!", LevelEmergency, ""},
		{"Emergência.", LevelEmergency, ""},
		{"Eva, só corro", LevelEmergency, ""},
		{"Só Corvo!", LevelEmergency, ""},
		{"socorre", LevelEmergency, ""},
		{"socorra", LevelEmergency, ""},
		{"Eva, socoro", LevelEmergency, ""},
		{"sou corvo", LevelEmergency, ""},
		{"o carro", LevelNone, ""},
		{"sou cozinheira", LevelNone, ""},
		{"sou curioso sobre o tempo de hoje", LevelNone, ""},
		{"o sol está forte", LevelNone, ""},
		{"me ajuda a ligar a televisão", LevelNone, ""},
		{"me ajuda com a receita de bolo", LevelNone, ""},
		{"me ajuda a lembrar o nome da novela", LevelNone, ""},
		{"a ajuda do vizinho foi boa", LevelNone, ""},
		{"primeiros socorros no curso", LevelNone, ""},
		{"a temperatura cai de noite", LevelNone, ""},
		{"fala com meu filho que estou com saudade", LevelRecado, "estou com saudade"},
		{"Fala com meu filho, que venha me ver amanhã.", LevelRecado, "venha me ver amanhã."},
		{"manda um recado pro Júnior: comprei o pão", LevelRecado, "comprei o pão"},
		{"Oi Eva manda um recado pro Júnior que o remédio acabou", LevelRecado, "o remédio acabou"},
		{"manda um recado pro Júnior pedindo que me ligue", LevelRecado, "pedindo que me ligue"},
		{"fala com meu filho", LevelRecado, ""},
		{"fala com o meu filho", LevelRecado, ""},
		{"Boa eva, fala com o meu filho. Isto é um teste.", LevelRecado, "Isto é um teste."},
		// "pra"/"para" sem artigo e com "mas" no início (correção/adiamento).
		{"fala pra meu filho", LevelRecado, ""},
		{"fala pra o meu filho", LevelRecado, ""},
		{"fale pra meu filho que o remédio acabou", LevelRecado, "o remédio acabou"},
		{"fala para meu filho", LevelRecado, ""},
		{"fala pro meu filho", LevelRecado, ""},
		{"mas fala pra meu filho", LevelRecado, ""},
		{"mas fala para meu filho", LevelRecado, ""},
		{"mas fala pro meu filho", LevelRecado, ""},
		{"mas fala pra o meu filho, o remédio acabou", LevelRecado, "o remédio acabou"},
		{"mas fala pra junior, já falei com ele", LevelRecado, "já falei com ele"},
		{"mas fala pra meu filho. Isto é um teste.", LevelRecado, "Isto é um teste."},
		// "mas" não é gatilho sozinho: sem recado depois, segue para o agente.
		{"mas eu quero falar com meu filho", LevelNone, ""},
		// conversa normal segue para o agente
		{"que horas são", LevelNone, ""},
		{"o gato cai da mesa nos desenhos", LevelNone, ""},
		{"me conta uma história", LevelNone, ""},
		{"qual é o remédio das oito", LevelNone, ""},
		{"", LevelNone, ""},
	}
	for _, c := range cases {
		r := Classify(c.in)
		if r.Level != c.level || r.Message != c.msg {
			t.Errorf("Classify(%q) = {%q %q}, quer {%q %q}", c.in, r.Level, r.Message, c.level, c.msg)
		}
	}
}

func TestParseConfirm(t *testing.T) {
	cases := map[string]Confirm{
		"sim":              ConfirmYes,
		"Sim, pode mandar": ConfirmYes,
		"pode mandar":      ConfirmYes,
		"Pode mandar.":     ConfirmYes,
		"não, deixa":       ConfirmNo,
		"Não":              ConfirmNo,
		"deixa pra lá":     ConfirmNo,
		"cancela":          ConfirmNo,
		"não, pode mandar": ConfirmNo,
		"vou mandar para o seu filho que eu estou bem posso mandar": ConfirmUnknown,
		"":               ConfirmUnknown,
		"que dia é hoje": ConfirmUnknown,
	}
	for in, want := range cases {
		if got := ParseConfirm(in); got != want {
			t.Errorf("ParseConfirm(%q) = %v, quer %v", in, got, want)
		}
	}
}

func TestSDPValido(t *testing.T) {
	sdp := BuildOfferSDP()
	for _, want := range []string{"v=0\r\n", "m=audio 9 UDP/TLS/RTP/SAVPF 111", "a=fingerprint:sha-256 ", "a=setup:actpass", "a=ice-ufrag:", "a=ice-pwd:", "a=rtpmap:111 opus/48000/2"} {
		if !containsStr(sdp, want) {
			t.Errorf("SDP sem %q:\n%s", want, sdp)
		}
	}
	if sdp[len(sdp)-2:] != "\r\n" {
		t.Error("SDP deve terminar em CRLF")
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
