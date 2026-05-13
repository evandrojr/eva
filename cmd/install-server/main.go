package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

var runtimeGOARCH = runtime.GOARCH

func main() {
	binaryPath := findBinary()
	if binaryPath == "" {
		log.Fatal("eva binary not found — place it alongside this program or pass the path as argument")
	}

	port := "11314"
	if len(os.Args) > 2 {
		port = os.Args[2]
	} else if len(os.Args) > 1 && !isPort(os.Args[1]) {
		binaryPath = os.Args[1]
	} else if len(os.Args) > 1 && isPort(os.Args[1]) {
		port = os.Args[1]
	}

	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("port %s is not available: %v", port, err)
	}

	ip := wirelessIP()
	if ip == "" {
		ip = firstNonLoopbackIP()
	}

	fi, _ := os.Stat(binaryPath)
	arch := binaryArch(binaryPath)
	fmt.Println("── EVA Install Server ──────────────────────────────")
	fmt.Printf("  Binary: %s (%d bytes, %s)\n", binaryPath, fi.Size(), arch)
	fmt.Printf("  Port:   %s\n", port)
	if ip != "" {
		fmt.Printf("  IP:     %s\n", ip)
	}
	fmt.Println("─────────────────────────────────────────────────────")
	fmt.Println()
	fmt.Printf("  curl -sL http://%s:%s/install/eva -o /tmp/eva && chmod +x /tmp/eva && sudo /tmp/eva -install\n", ip, port)
	if arch != "" && arch != runtimeGOARCH {
		fmt.Printf("  ⚠  Binary is %s but this machine is %s\n", arch, runtimeGOARCH)
		fmt.Printf("  → Cross-compile: GOARCH=%s GOOS=linux go build -o eva-%s .\n", runtimeGOARCH, runtimeGOARCH)
	}
	fmt.Println()

	http.HandleFunc("/install/eva", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", "attachment; filename=eva")
		http.ServeFile(w, r, binaryPath)
	})

	http.HandleFunc("/install/eva/arch", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "%s", arch)
	})

	log.Printf("serving on http://%s:%s (%s)", ip, port, arch)
	log.Fatal(http.Serve(ln, nil))
}

func findBinary() string {
	candidates := []string{"./eva", "/usr/local/bin/eva"}
	if len(os.Args) > 1 && !isPort(os.Args[1]) {
		candidates = append([]string{os.Args[1]}, candidates...)
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func isPort(s string) bool {
	if len(s) < 1 || len(s) > 5 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func wirelessIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if len(iface.Name) >= 2 && iface.Name[:2] == "wl" {
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok {
					if ip := ipNet.IP.To4(); ip != nil && !ip.IsLoopback() {
						return ip.String()
					}
				}
			}
		}
	}
	return ""
}

func firstNonLoopbackIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok {
				if ip := ipNet.IP.To4(); ip != nil && !ip.IsLoopback() {
					return ip.String()
				}
			}
		}
	}
	return ""
}

func binaryArch(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var hdr [20]byte
	if _, err := f.Read(hdr[:]); err != nil {
		return ""
	}
	if hdr[0] != 0x7f || hdr[1] != 'E' || hdr[2] != 'L' || hdr[3] != 'F' {
		return ""
	}
	machine := binary.LittleEndian.Uint16(hdr[18:20])
	switch machine {
	case 0x3e:
		return "amd64"
	case 0xb7:
		return "arm64"
	case 0x28:
		return "arm"
	case 0x3c:
		return "386"
	case 0xf3:
		return "riscv64"
	default:
		return fmt.Sprintf("arch_0x%x", machine)
	}
}
