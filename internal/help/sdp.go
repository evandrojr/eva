package help

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
)

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func randToken(n int) string {
	const alpha = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	rand.Read(b)
	for i := range b {
		b[i] = alpha[int(b[i])%len(alpha)]
	}
	return string(b)
}

// BuildOfferSDP monta uma oferta WebRTC de áudio (Opus) sintaticamente
// válida (RFC 8866 + JSEP): ICE ufrag/pwd, fingerprint DTLS, setup actpass.
// No dia 1 a chamada serve só para o Element do filho tocar; a mídia ao
// vivo não é estabelecida (o fingerprint é aleatório, sem certificado
// por trás), então ao atender a chamada cai logo.
func BuildOfferSDP() string {
	var fp strings.Builder
	raw := make([]byte, 32)
	rand.Read(raw)
	for i, b := range raw {
		if i > 0 {
			fp.WriteByte(':')
		}
		fmt.Fprintf(&fp, "%02X", b)
	}
	sid := make([]byte, 8)
	rand.Read(sid)
	sessionID := binary.BigEndian.Uint64(sid) >> 1
	ssrc := binary.BigEndian.Uint32(sid[:4])
	msid := randToken(36)
	lines := []string{
		"v=0",
		fmt.Sprintf("o=- %d 2 IN IP4 127.0.0.1", sessionID),
		"s=-",
		"t=0 0",
		"a=group:BUNDLE 0",
		"a=extmap-allow-mixed",
		"a=msid-semantic: WMS " + msid,
		"m=audio 9 UDP/TLS/RTP/SAVPF 111",
		"c=IN IP4 0.0.0.0",
		"a=rtcp:9 IN IP4 0.0.0.0",
		"a=ice-ufrag:" + randToken(4),
		"a=ice-pwd:" + randToken(24),
		"a=ice-options:trickle",
		"a=fingerprint:sha-256 " + fp.String(),
		"a=setup:actpass",
		"a=mid:0",
		"a=sendrecv",
		"a=msid:" + msid + " " + randToken(36),
		"a=rtcp-mux",
		"a=rtpmap:111 opus/48000/2",
		"a=rtcp-fb:111 transport-cc",
		"a=fmtp:111 minptime=10;useinbandfec=1",
		fmt.Sprintf("a=ssrc:%d cname:%s", ssrc, randToken(16)),
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
