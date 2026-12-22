package config

import "testing"

// An empty path setting reaches the container as an empty string when .env
// holds the name with no value; it must not replace the default.
func TestLoadKeepsDefaultForEmptyPaths(t *testing.T) {
	t.Setenv("ENV", "development")
	for _, k := range []string{"BACKUP_SCRIPT_PATH", "RESTORE_SCRIPT_PATH", "MEDIA_SIGNING_SECRET_FILE"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{
		"BACKUP_SCRIPT_PATH":        cfg.BackupScriptPath,
		"RESTORE_SCRIPT_PATH":       cfg.RestoreScriptPath,
		"MEDIA_SIGNING_SECRET_FILE": cfg.Upload.SigningSecretFile,
	} {
		if got == "" {
			t.Errorf("%s: empty value replaced the default", name)
		}
	}
}
