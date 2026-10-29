package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCLIProcess(t *testing.T) {
	if os.Getenv("STARTER_CLI_TEST") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"starter-b"}, os.Args[i+1:]...)
			main()
			return
		}
	}
	t.Fatal("missing CLI arguments")
}

func TestCLIExitAndDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		code    int
		message string
	}{
		{"help", []string{"--help"}, 0, "Usage:"},
		{"invalid flag", []string{"--invalid-option"}, 1, "unknown flag"},
		{"missing config", []string{"--config", "missing.toml"}, 1, "Error loading config"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-test.run=^TestCLIProcess$", "--"}, tc.args...)
			cmd := exec.Command(os.Args[0], args...)
			cmd.Dir = t.TempDir()
			cmd.Env = append(os.Environ(), "STARTER_CLI_TEST=1")
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			_ = cmd.Run()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code {
				t.Fatalf("unexpected exit: %v; stderr: %s", cmd.ProcessState, stderr.String())
			}
			if !strings.Contains(stdout.String()+stderr.String(), tc.message) {
				t.Fatalf("missing diagnostic %q: %s%s", tc.message, stdout.String(), stderr.String())
			}
			if tc.code != 0 && stdout.Len() != 0 {
				t.Fatalf("diagnostics must stay off stdout: %s", stdout.String())
			}
		})
	}
}
