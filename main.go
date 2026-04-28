// EVA - entry point
package main

import (
"embed"
"log"
"os"

"github.com/eva/agent/internal/server"
)

//go:embed web/index.html web/marked.min.js
var webFiles embed.FS

func main() {
if err := server.Run(os.Args, webFiles); err != nil {
log.Fatal(err)
}
}
