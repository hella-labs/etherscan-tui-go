package config

import (
	"testing"
)

func TestLoadEnvAndAPIKey(t *testing.T) {
	t.Setenv("ETHERSCAN_API_KEY", "test-api-key")
	LoadEnv()
	if got := APIKey(); got != "test-api-key" {
		t.Fatalf("APIKey() = %q, want test-api-key", got)
	}

	t.Setenv("ETHERSCAN_API_KEY", "")
	LoadEnv()
	if got := APIKey(); got != "" {
		t.Fatalf("APIKey() = %q, want empty", got)
	}
}
