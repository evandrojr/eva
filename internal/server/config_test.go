package server

import (
	"testing"
)

func TestParseArgs_Defaults(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "11313" {
		t.Errorf("Port = %q, want 11313", cfg.Port)
	}
	if !cfg.PermInternet {
		t.Error("PermInternet should default to true")
	}
	if cfg.Web || cfg.Interactive || cfg.Terminal || cfg.Install {
		t.Error("boolean flags should default to false")
	}
}

func TestParseArgs_WebFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-web"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Web {
		t.Error("Web should be true")
	}
}

func TestParseArgs_ExecuteFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-e", "list files"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Execute != "list files" {
		t.Errorf("Execute = %q, want %q", cfg.Execute, "list files")
	}
}

func TestParseArgs_PortFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-port", "8080"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
}

func TestParseArgs_HelpShort(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-h"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Help {
		t.Error("Help should be true for -h")
	}
}

func TestParseArgs_HelpLong(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "--help"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Help {
		t.Error("Help should be true for --help")
	}
}

func TestParseArgs_LanAndPort(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-lan", "-port", "9000"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Lan {
		t.Error("Lan should be true")
	}
	if cfg.Port != "9000" {
		t.Errorf("Port = %q, want 9000", cfg.Port)
	}
}

func TestParseArgs_InteractiveFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-i"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Interactive {
		t.Error("Interactive should be true")
	}
}

func TestParseArgs_ModelFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-m", "deepseek-chat"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Model != "deepseek-chat" {
		t.Errorf("Model = %q, want deepseek-chat", cfg.Model)
	}
}

func TestParseArgs_YesFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-y"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Yes {
		t.Error("Yes should be true")
	}
}

func TestParseArgs_SetupFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-setup"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Setup {
		t.Error("Setup should be true")
	}
}

func TestParseArgs_MultipleFlags(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-web", "-lan", "-port", "7777", "-verbose"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Web || !cfg.Lan || !cfg.Verbose || cfg.Port != "7777" {
		t.Errorf("multi-flag parse failed: %+v", cfg)
	}
}

func TestParseArgs_ExecuteFileFlag(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-ef", "/tmp/task.txt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ExecuteFile != "/tmp/task.txt" {
		t.Errorf("ExecuteFile = %q, want /tmp/task.txt", cfg.ExecuteFile)
	}
}

func TestParseArgs_InternetFalse(t *testing.T) {
	cfg, err := ParseArgs([]string{"eva", "-internet=false"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PermInternet {
		t.Error("PermInternet should be false when -internet=false")
	}
}
