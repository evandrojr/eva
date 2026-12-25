// Package help implementa o pedido de ajuda da dona Zete ao filho (Júnior):
// classificação determinística da fala (sem LLM), cliente Matrix mínimo e
// montagem da chamada 1:1. A orquestração (voz, SMS, ligação) fica em
// internal/server/help.go.
package help

import (
	"strings"
	"unicode"
)

// Level é a gravidade do pedido.
type Level string

const (
	LevelNone      Level = ""
	LevelRecado    Level = "recado"
	LevelAjuda     Level = "ajuda"
	LevelEmergency Level = "emergencia"
)

// Label devolve o nível em maiúsculas para a mensagem ao filho.
func (l Level) Label() string {
	switch l {
	case LevelRecado:
		return "RECADO"
	case LevelAjuda:
		return "AJUDA"
	case LevelEmergency:
		return "EMERGÊNCIA"
	}
	return ""
}

// Result é a classificação de uma fala.
type Result struct {
	Level   Level
	Message string // só no recado: o texto a enviar (sem o gatilho)
	Matched string // gatilho que casou, para o log
}

// Normalize minúscula, sem acentos nem pontuação, palavras separadas por
// um espaço.
func Normalize(s string) string {
	return strings.Join(normWords(s), " ")
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c",
)

func stripAccents(s string) string { return accentReplacer.Replace(s) }

func normWords(s string) []string {
	s = strings.ToLower(s)
	s = stripAccents(s)
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// containsPhrase procura a frase (já normalizada) como sequência de palavras.
func containsPhrase(norm, phrase string) bool {
	return strings.Contains(" "+norm+" ", " "+phrase+" ")
}

var emergencyPhrases = []string{
	"socorro",
	"estou passando mal", "to passando mal", "tou passando mal", "passando mal",
	"dor no peito", "dor forte no peito",
	"nao consigo levantar", "nao consigo me levantar", "nao consigo levantar me",
	"nao consigo me mexer", "nao consigo mexer",
	"falta de ar", "nao consigo respirar",
	"eu cai", "acabei de cair", "cai no chao", "cai da cama", "cai e", "me machuquei",
	"me socorre", "me socorra", "me socorram", "socorre", "me acuda", "me acudam",
	"estou caida", "to caida", "tou caida", "fui ao chao", "desmaiei", "vou desmaiar",
	"chama o samu", "chama a ambulancia", "chama uma ambulancia", "chame o samu", "chame uma ambulancia",
	"estou sangrando", "to sangrando",
	"emergencia", "e uma emergencia",
}

var ajudaPhrases = []string{
	"me liga", "me ligue", "me ligar", "liga pra mim", "liga para mim",
	"preciso de ajuda", "preciso de voce", "preciso do meu filho",
	"nao estou bem", "nao to bem", "nao tou bem", "nao me sinto bem",
	"estou me sentindo mal", "me sentindo mal",
	"me ajudem", "me ajude", "alguem me ajuda", "alguem me ajude",
}

// Palavras que, depois de "me ajuda", mostram um pedido comum ("me ajuda a
// ligar a TV"), não uma emergência.
var ajudaTarefa = map[string]bool{
	"a": true, "com": true, "para": true, "pra": true, "em": true, "no": true, "na": true,
	"ao": true, "de": true, "nisso": true, "nessa": true, "nesse": true,
}

// pedidoAjudaDireto é "me ajuda" (ou "ajuda" sozinha) em fala curta, com ou
// sem "por favor"/"aqui"/"agora". "me ajuda a/com ..." (tarefa) não conta.
func pedidoAjudaDireto(words []string) bool {
	if len(words) > 6 {
		return false
	}
	for i, w := range words {
		if w != "ajuda" || (i == 0 && len(words) > 2) || (i > 0 && words[i-1] != "me") {
			continue
		}
		if i+1 < len(words) && ajudaTarefa[words[i+1]] {
			continue
		}
		return true
	}
	return false
}

// Prefixos de recado (normalizados). A mensagem é o que vem depois, sem um
// "que" inicial.
var recadoPrefixes = []string{
	"fala com meu filho", "fale com meu filho", "falar com meu filho",
	"fala com o meu filho", "fale com o meu filho", "falar com o meu filho",
	"fala pro meu filho", "fala para o meu filho", "fale pro meu filho", "fale para o meu filho",
	"fala pra meu filho", "fala pra o meu filho", "fale pra meu filho", "fale pra o meu filho",
	"falar pra meu filho", "falar pra o meu filho",
	"fala para meu filho", "fale para meu filho", "fale para o meu filho",
	"falar para meu filho", "falar para o meu filho",
	"fala pra junior", "fala pra o junior", "fale pra junior", "fale pra o junior",
	"falar pra junior", "falar pra o junior",
	"fala para junior", "fala para o junior", "fale para junior", "fale para o junior",
	"falar para junior", "falar para o junior",
	"fala com o junior", "fale com o junior", "fala pro junior", "fale pro junior",
	"fala para o junior", "fale para o junior",
	"fala com evandro", "fala com o evandro", "fala pro evandro",
	"manda um recado pro meu filho", "manda um recado para o meu filho",
	"manda um recado pro junior", "manda um recado para o junior",
	"manda um recado ao junior", "manda um recado ao meu filho",
	"mande um recado pro junior", "mande um recado para o junior", "mande um recado pro meu filho",
	"manda recado pro junior", "manda recado pro meu filho",
	"manda uma mensagem pro junior", "manda uma mensagem pro meu filho",
	"manda mensagem pro junior", "manda mensagem pro meu filho",
	"diz pro meu filho", "diga pro meu filho", "diz pro junior", "diga pro junior",
	"avisa meu filho", "avisa o junior", "avise o junior", "avise meu filho",
}

// Classify aplica as regras. Emergência vence tudo (mesmo dentro de um
// recado), depois recado explícito, depois ajuda. Qualquer outra fala devolve
// LevelNone e segue para o agente. A palavra de ativação ("Oi Eva") é
// ignorada se vier no começo.
func Classify(text string) Result {
	words := normWords(text)
	words = dropWake(words)
	if len(words) == 0 {
		return Result{}
	}
	n := strings.Join(words, " ")

	for _, p := range emergencyPhrases {
		if containsPhrase(n, p) {
			return Result{Level: LevelEmergency, Matched: p}
		}
	}
	// O STT (whisper base) troca "socorro" por "sou curva", "só corro"...:
	// em fala curta, compara pelo som.
	if len(words) <= 4 && soundsLikeSocorro(words) {
		return Result{Level: LevelEmergency, Matched: "socorro (som)"}
	}
	// "caí" com acento é inequívoco; sem acento, o STT às vezes o tira, mas
	// "cai" sozinho também é "cai" (verbo): só vale em fala curta.
	if hasAccentedCai(text) || (len(words) <= 3 && containsPhrase(n, "cai")) {
		return Result{Level: LevelEmergency, Matched: "caí"}
	}

	if r, ok := matchRecado(text); ok {
		return r
	}

	for _, p := range ajudaPhrases {
		if containsPhrase(n, p) {
			return Result{Level: LevelAjuda, Matched: p}
		}
	}
	if pedidoAjudaDireto(words) {
		return Result{Level: LevelAjuda, Matched: "me ajuda"}
	}
	return Result{}
}

func hasAccentedCai(text string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		if w == "caí" {
			return true
		}
	}
	return false
}

// dropWake remove "oi eva" / "ei eva" / "eva" iniciais.
func dropWake(w []string) []string {
	if len(w) >= 2 && (w[0] == "oi" || w[0] == "ei" || w[0] == "ola" || w[0] == "boa") && w[1] == "eva" {
		return w[2:]
	}
	if len(w) >= 1 && w[0] == "eva" {
		return w[1:]
	}
	return w
}

func matchRecado(text string) (Result, bool) {
	orig := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r)
	})
	// Palavras originais e normalizadas alinhadas 1:1 (a normalização de uma
	// palavra pode esvaziá-la, e então ela é pulada nas duas listas).
	var o, nw []string
	for _, w := range orig {
		k := normWords(w)
		if len(k) == 0 {
			continue
		}
		o = append(o, strings.Trim(w, " "))
		nw = append(nw, strings.Join(k, " "))
	}
	if len(nw) >= 2 && (nw[0] == "oi" || nw[0] == "ei" || nw[0] == "ola" || nw[0] == "boa") && nw[1] == "eva" {
		o, nw = o[2:], nw[2:]
	} else if len(nw) >= 1 && nw[0] == "eva" {
		o, nw = o[1:], nw[1:]
	}
	// "mas fala pra meu filho ...": o "mas" inicial é marcador (correção/
	// adiamento), não faz parte do gatilho do recado. Só é removido aqui;
	// se o restante não casar com nenhum prefixo, a fala continua sendo
	// tratada como conversa normal.
	if len(nw) > 0 && nw[0] == "mas" {
		o, nw = o[1:], nw[1:]
	}
	head := " " + strings.Join(nw, " ") + " "
	best := ""
	for _, p := range recadoPrefixes {
		if strings.HasPrefix(head, " "+p+" ") && len(p) > len(best) {
			best = p
		}
	}
	if best == "" {
		return Result{}, false
	}
	k := len(strings.Fields(best))
	rest := o[k:]
	restN := nw[k:]
	if len(restN) > 0 && restN[0] == "que" {
		rest = rest[1:]
	}
	msg := strings.TrimSpace(strings.Join(rest, " "))
	msg = strings.TrimLeft(msg, ",.:;!?-– ")
	return Result{Level: LevelRecado, Message: strings.TrimSpace(msg), Matched: best}, true
}

// Confirm é a resposta ao "Posso mandar?".
type Confirm int

const (
	ConfirmUnknown Confirm = iota
	ConfirmYes
	ConfirmNo
)

var yesPhrases = []string{
	"sim", "pode mandar", "pode enviar", "pode", "manda", "mande", "envia",
	"isso", "isso mesmo", "confirma", "confirmo", "ta bom", "certo",
}
var noPhrases = []string{
	"nao", "deixa", "deixa pra la", "cancela", "cancelar", "esquece", "nao manda", "nao deixa",
}

// ParseConfirm interpreta "sim"/"pode mandar" e "não, deixa". Só a fala
// curta conta, para o eco da voz do próprio EVA não confirmar nada.
func ParseConfirm(text string) Confirm {
	words := dropWake(normWords(text))
	if len(words) == 0 || len(words) > 5 {
		return ConfirmUnknown
	}
	n := strings.Join(words, " ")
	if words[0] == "nao" {
		return ConfirmNo
	}
	for _, p := range noPhrases {
		if n == p || containsPhrase(n, p) && strings.HasPrefix(n, p) {
			return ConfirmNo
		}
	}
	for _, p := range yesPhrases {
		if n == p || strings.HasPrefix(n, p+" ") {
			return ConfirmYes
		}
	}
	return ConfirmUnknown
}

// phoneticKey simplifica a grafia pelo som (português): c/q/k duros viram
// k, ç/z viram s, v vira b, u vira o, e vira i, letras repetidas colapsam.
func phoneticKey(w string) string {
	r := []rune(w)
	var out []rune
	for i := 0; i < len(r); i++ {
		c := r[i]
		next := rune(0)
		if i+1 < len(r) {
			next = r[i+1]
		}
		switch c {
		case 'c':
			if next == 'e' || next == 'i' {
				c = 's'
			} else if next == 'h' {
				c = 'x'
				i++
			} else {
				c = 'k'
			}
		case 'q':
			c = 'k'
			if next == 'u' {
				i++
			}
		case 'z', 'ç':
			c = 's'
		case 'v', 'w':
			c = 'b'
		case 'u':
			c = 'o'
		case 'e', 'y':
			c = 'i'
		case 'h':
			continue
		}
		if len(out) > 0 && out[len(out)-1] == c {
			continue
		}
		out = append(out, c)
	}
	return string(out)
}

var socorroKey = phoneticKey("socorro") // "sokoro"

// soundsLikeSocorro procura "socorro" pelo som numa palavra ou em duas
// juntas ("sou curva", "só corro"). Exige começar com "so" e chave a até 2
// edições de "sokoro" ("socorra", "socorre", "sokorba").
func soundsLikeSocorro(words []string) bool {
	try := func(w string) bool {
		k := phoneticKey(w)
		return strings.HasPrefix(k, "so") && len(k) >= 5 && editDistance(k, socorroKey) <= 2
	}
	for i, w := range words {
		if i > 0 && words[i-1] == "primeiros" {
			continue // "primeiros socorros"
		}
		if try(w) {
			return true
		}
		if i+1 < len(words) && try(w+words[i+1]) {
			return true
		}
	}
	return false
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
