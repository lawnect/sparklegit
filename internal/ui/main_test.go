package ui

import (
	"os"
	"testing"
)

// TestMain isolates all UI tests from the user's real SparkleGit config/cache.
// Without this, any test that exercises a settings/theme/language save path
// (or NewApp generating telemetry IDs) can overwrite ~/.config/sparklegit/config.json.
func TestMain(m *testing.M) {
	if tmp, err := os.MkdirTemp("", "sparklegit-ui-test-xdg-*"); err == nil {
		defer os.RemoveAll(tmp)
		_ = os.Setenv("XDG_CONFIG_HOME", tmp)
	}
	os.Exit(m.Run())
}
