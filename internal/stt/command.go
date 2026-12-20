package stt

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"github.com/eva/agent/internal/audio"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// writeTempWAV grava o áudio em um arquivo temporário para mecanismos baseados em CLI.
func writeTempWAV(audioData Audio) (path string, cleanup func(), err error) {
	file, err := os.CreateTemp("", "companhia-stt-*.wav")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}
	if err := audio.WriteWAV(file, audioData.PCM, audioData.SampleRate, 1); err != nil {
		cleanup()
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return file.Name(), cleanup, nil
}

// runCommand executa o motor de STT e devolve stdout, stderr e o erro eventual.
func runCommand(ctx context.Context, binary string, args []string, env map[string]string) (string, string, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	if len(env) > 0 {
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cmd.Env = os.Environ()
		for _, k := range keys {
			cmd.Env = append(cmd.Env, k+"="+env[k])
		}
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// transcriptionFromOutput remove linhas de log e devolve apenas o texto transcrito.
func transcriptionFromOutput(output string, ignoredPrefixes []string) string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(ansiPattern.ReplaceAllString(line, ""))
		if line == "" {
			continue
		}
		ignored := false
		for _, prefix := range ignoredPrefixes {
			if strings.HasPrefix(line, prefix) {
				ignored = true
				break
			}
		}
		if !ignored {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, " ")
}

func tail(text string, limit int) string {
	text = strings.TrimSpace(text)
	if len(text) <= limit {
		return text
	}
	return text[len(text)-limit:]
}

func validateAudio(audioData Audio) error {
	if len(audioData.PCM) == 0 {
		return fmt.Errorf("áudio vazio")
	}
	if audioData.SampleRate <= 0 {
		return fmt.Errorf("sample_rate inválido")
	}
	return nil
}
