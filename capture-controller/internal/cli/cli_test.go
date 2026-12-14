package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStopRejectsConflictingSaveFlags(t *testing.T) {
	cases := [][]string{
		{"--discard", "--save", "out.sal"},
		{"--discard", "--force-save"},
		{"--save", "out.sal", "--force-save"},
		{"--all", "--save", "out.sal"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := runStop(args, Options{Stdout: &stdout, Stderr: &stderr}); code != 2 {
			t.Fatalf("args %v: code = %d, want 2（stderr: %s）", args, code, stderr.String())
		}
	}
}

func TestServeArgsOnlyForwardsExistingConfig(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(existing, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "capture-controller.yaml")

	cases := []struct {
		name       string
		configPath string
		mock       bool
		want       []string
	}{
		{"missing config", missing, false, []string{"serve", "--api", "127.0.0.1:8765"}},
		{"existing config", existing, true, []string{"serve", "--api", "127.0.0.1:8765", "--config", existing, "--mock"}},
		{"empty config", "", false, []string{"serve", "--api", "127.0.0.1:8765"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := serveArgs("127.0.0.1:8765", tc.configPath, tc.mock); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("serveArgs() = %v, want %v", got, tc.want)
			}
		})
	}
}
