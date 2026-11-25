package config

import (
	"os"
	"strings"
)

// legacyEnvPrefix is the variable prefix from before the Lumen rename; existing .env files still use it.
const legacyEnvPrefix = "ARTEX_"

// AliasLegacyEnv copies each legacy ARTEX_X variable onto LUMEN_X unless LUMEN_X is already set,
// then unsets the legacy copy so a secret isn't left behind after the environment is sealed.
// Call it first in main, before anything reads a LUMEN_ variable.
func AliasLegacyEnv() {
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		name, ok := strings.CutPrefix(k, legacyEnvPrefix)
		if !ok || name == "" {
			continue
		}
		if _, set := os.LookupEnv("LUMEN_" + name); !set {
			os.Setenv("LUMEN_"+name, v)
		}
		os.Unsetenv(k)
	}
}
