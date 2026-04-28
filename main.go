// EVA - entry point
package main

import (
"embed"
"log"
"os"

"github.com/eva/agent/internal/server"
)

//go:embed web/index.html web/marked.min.js web/favicon.svg web/xterm.min.js web/xterm.css web/xterm-addon-fit.min.js
var webFiles embed.FS

func main() {
if err := server.Run(os.Args, webFiles); err != nil {
log.Fatal(err)
}
}
