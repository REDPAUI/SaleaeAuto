package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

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
