package config

import (
	"os"
	"testing"
)

func TestAliasLegacyEnv(t *testing.T) {
	t.Setenv(legacyEnvPrefix+"ALIAS_TEST_A", "legacy")
	t.Setenv(legacyEnvPrefix+"ALIAS_TEST_B", "legacy")
	t.Setenv("LUMEN_ALIAS_TEST_B", "lumen")
	t.Setenv("LUMEN_ALIAS_TEST_A", "")
	os.Unsetenv("LUMEN_ALIAS_TEST_A")
	AliasLegacyEnv()
	if got := os.Getenv("LUMEN_ALIAS_TEST_A"); got != "legacy" {
		t.Fatalf("A = %q, want the legacy value", got)
	}
	if got := os.Getenv("LUMEN_ALIAS_TEST_B"); got != "lumen" {
		t.Fatalf("B = %q, an explicit LUMEN_ value must win", got)
	}
	for _, k := range []string{"ALIAS_TEST_A", "ALIAS_TEST_B"} {
		if _, ok := os.LookupEnv(legacyEnvPrefix + k); ok {
			t.Fatalf("legacy %s copy must be removed", k)
		}
	}
}
