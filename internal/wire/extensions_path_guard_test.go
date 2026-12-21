package wire

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped image must keep extensions in the data volume, and must not
// lose sight of content already at the old place.
func TestImageKeepsExtensionsInDataVolume(t *testing.T) {
	root := filepath.Join("..", "..")
	for file, want := range map[string]string{
		"Dockerfile":         "ENV EXTENSIONS_PATH=/app/data/extensions",
		"docker-compose.yml": "EXTENSIONS_PATH=${EXTENSIONS_PATH:-/app/data/extensions}",
	} {
		raw, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s lacks %q", file, want)
		}
	}

	script, err := os.ReadFile(filepath.Join(root, "docker-entrypoint.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		old, now bool // content at the old and new folders
		set      string
		want     string
	}{
		{"fresh install", false, false, "/data/extensions", "/data/extensions"},
		{"content at the old path", true, false, "/data/extensions", "/extensions"},
		{"content already moved", true, true, "/data/extensions", "/data/extensions"},
		{"operator chose a path", true, false, "/elsewhere", "/elsewhere"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := t.TempDir()
			// Run the real script against a stand-in /app, as a non-root user.
			run := filepath.Join(app, "entrypoint.sh")
			body := strings.ReplaceAll(string(script), "/app", app)
			if err := os.WriteFile(run, []byte(body), 0o700); err != nil {
				t.Fatal(err)
			}
			stub := filepath.Join(app, "id")
			if err := os.WriteFile(stub, []byte("#!/bin/sh\necho 1000\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			for dir, filled := range map[string]bool{"extensions": tc.old, "data/extensions": tc.now} {
				if filled {
					if err := os.MkdirAll(filepath.Join(app, dir, "pack"), 0o700); err != nil {
						t.Fatal(err)
					}
				}
			}
			set := tc.set
			if set == "/data/extensions" {
				set = app + set
			}
			want := tc.want
			if want != "/elsewhere" {
				want = app + want
			}
			cmd := exec.Command("sh", run, "sh", "-c", `printf %s "$EXTENSIONS_PATH"`)
			cmd.Env = []string{"PATH=" + app + ":" + os.Getenv("PATH"), "EXTENSIONS_PATH=" + set}
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != want {
				t.Errorf("EXTENSIONS_PATH = %q, want %q", out, want)
			}
		})
	}
}
