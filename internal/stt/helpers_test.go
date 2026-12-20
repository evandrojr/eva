package stt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func writeFakeBinary(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-stt")
	content := "#!/bin/sh\n" + script
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func sampleAudio() Audio {
	return Audio{PCM: make([]int16, 16000), SampleRate: 16000}
}
