package wire

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Database tests skip without a database, so `make test-int` must not report
// success when none is configured or none of them ran.
func TestMakeTestIntNeedsADatabase(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make not installed")
	}
	makefile, err := filepath.Abs(filepath.Join("..", "..", "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	// A stand-in go that "passes" the given output without running anything.
	// The target runs in a temporary folder, so its log lands there.
	stubDir := t.TempDir()
	stub := "#!/bin/sh\nprintf '%s\\n' \"$STUB_OUTPUT\"\n"
	if err := os.WriteFile(filepath.Join(stubDir, "go"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, dsn, output string
		ok                bool
	}{
		{"no database configured", "", "--- PASS: TestDB_X", false},
		{"every database test skipped", "root@tcp(127.0.0.1:1)/", "--- SKIP: TestDB_X\nok", false},
		{"database tests ran", "root@tcp(127.0.0.1:1)/", "--- PASS: TestDB_X\nok", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("make", "-s", "-C", t.TempDir(), "-f", makefile, "test-int")
			cmd.Env = []string{
				"PATH=" + stubDir + ":" + os.Getenv("PATH"),
				"CHRONICLE_TEST_DB_DSN=" + tc.dsn,
				"STUB_OUTPUT=" + tc.output,
			}
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want success %v\n%s", err, tc.ok, out)
			}
		})
	}
}
