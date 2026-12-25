// Command alexa-relay repassa só /api/alexa/chat e /api/alexa/result para o EVA
// que roda no celular (Termux), por dentro da Tailscale.
//
// Motivo: o app Tailscale do Android não faz Funnel, e o Funnel de um nó Linux
// não alcançou o IP Tailscale do celular direto (proxy error: context canceled).
// Então o Funnel aponta para este relay em 127.0.0.1, que fala com o celular.
//
//	alexa-relay -listen 127.0.0.1:11315 -target http://100.64.159.34:11314
//	tailscale funnel --bg http://127.0.0.1:11315
//
// A autenticação (Bearer) continua no EVA; o relay só filtra caminho e método.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:11315", "endereço local (o Funnel aponta para cá)")
	target := flag.String("target", "http://100.64.159.34:11314", "listener Alexa do EVA (EVA_ALEXA_ADDR)")
	flag.Parse()

	u, err := url.Parse(*target)
	if err != nil || u.Host == "" {
		log.Fatalf("target inválido: %q", *target)
	}
	rp := httputil.NewSingleHostReverseProxy(u)
	rp.Transport = &http.Transport{ResponseHeaderTimeout: 12 * time.Second, IdleConnTimeout: 60 * time.Second}

	mux := http.NewServeMux()
	allow := func(method string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
			rp.ServeHTTP(w, r)
		}
	}
	mux.HandleFunc("/api/alexa/chat", allow(http.MethodPost))
	mux.HandleFunc("/api/alexa/result", allow(http.MethodGet))

	srv := &http.Server{
		Addr:              *listen,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	log.Printf("alexa-relay %s -> %s", *listen, u)
	log.Fatal(srv.ListenAndServe())
}
