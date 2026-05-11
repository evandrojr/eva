package server

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
)

var terminalEnabled bool

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// termMsg is the JSON envelope for terminal WebSocket messages.
type termMsg struct {
	Type string `json:"type"`           // "data" | "resize"
	Data string `json:"data,omitempty"` // terminal input/output
	Cols uint16 `json:"cols,omitempty"`
	Rows uint16 `json:"rows,omitempty"`
}

func registerTerminalHandlers() {
	// GET /terminal/enabled — frontend polls this to know if terminal is available.
	http.HandleFunc("/terminal/enabled", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"enabled": terminalEnabled})
	})

	// GET /terminal/ws — WebSocket PTY handler.
	http.HandleFunc("/terminal/ws", func(w http.ResponseWriter, r *http.Request) {
		if !terminalEnabled {
			http.Error(w, "terminal disabled — start eva with -terminal flag", 403)
			return
		}
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("terminal ws upgrade: %v", err)
			return
		}
		defer conn.Close()

		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/bash"
		}
		cmd := exec.Command(shell)
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")

		ptmx, err := pty.Start(cmd)
		if err != nil {
			conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"data","data":"Erro ao abrir terminal: `+err.Error()+`\r\n"}`))
			return
		}
		defer func() {
			cmd.Process.Kill()
			ptmx.Close()
		}()

		var wsMu sync.Mutex

		// PTY → WebSocket
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := ptmx.Read(buf)
				if n > 0 {
					msg, _ := json.Marshal(termMsg{Type: "data", Data: string(buf[:n])})
					wsMu.Lock()
					conn.WriteMessage(websocket.TextMessage, msg)
					wsMu.Unlock()
				}
				if err != nil {
					return
				}
			}
		}()

		// WebSocket → PTY
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg termMsg
			if err := json.Unmarshal(raw, &msg); err != nil {
				// raw bytes fallback
				ptmx.Write(raw)
				continue
			}
			switch msg.Type {
			case "data":
				ptmx.Write([]byte(msg.Data))
			case "resize":
				if msg.Cols > 0 && msg.Rows > 0 {
					pty.Setsize(ptmx, &pty.Winsize{Cols: msg.Cols, Rows: msg.Rows})
				}
			}
		}
	})
}
