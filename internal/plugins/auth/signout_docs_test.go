package auth

import (
	"os"
	"strings"
	"testing"
)

// The deployment guide's "sign everyone out" command names Redis keys by
// prefix; a renamed prefix would leave it deleting nothing.
func TestDeploymentGuideNamesSessionKeys(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/deployment.md")
	if err != nil {
		t.Fatal(err)
	}
	guide := string(raw)
	for _, prefix := range []string{sessionKeyPrefix, userSessionsKeyPrefix, trustedDeviceKeyPrefix, userTrustedKeyPrefix} {
		if !strings.Contains(guide, "'"+prefix+"*'") {
			t.Errorf("docs/deployment.md does not name the %q keys", prefix)
		}
	}
}
