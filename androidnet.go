package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// No Termux/Android não há /etc/resolv.conf nem /etc/ssl: um binário Go
// estático cai em [::1]:53 e não acha certificados. Quando $PREFIX existe e
// /etc/resolv.conf não, usa o resolv.conf e o cert.pem do Termux.
func init() {
	prefix := os.Getenv("PREFIX")
	if prefix == "" {
		return
	}
	if _, err := os.Stat("/etc/resolv.conf"); err == nil {
		return
	}
	if os.Getenv("SSL_CERT_FILE") == "" {
		cert := filepath.Join(prefix, "etc", "tls", "cert.pem")
		if _, err := os.Stat(cert); err == nil {
			os.Setenv("SSL_CERT_FILE", cert)
		}
	}
	data, err := os.ReadFile(filepath.Join(prefix, "etc", "resolv.conf"))
	if err != nil {
		return
	}
	var servers []string
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "nameserver" {
			servers = append(servers, net.JoinHostPort(f[1], "53"))
		}
	}
	if len(servers) == 0 {
		return
	}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			var lastErr error
			for _, s := range servers {
				c, err := d.DialContext(ctx, network, s)
				if err == nil {
					return c, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}
