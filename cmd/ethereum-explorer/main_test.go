package main

import "testing"

func TestConfiguredAPIKey(t *testing.T) {
	t.Setenv("ETHERSCAN_API_KEY", "")
	if _, err := configuredAPIKey(); err == nil {
		t.Fatal("configuredAPIKey should reject a missing API key")
	}

	t.Setenv("ETHERSCAN_API_KEY", "test-key")
	if got, err := configuredAPIKey(); err != nil || got != "test-key" {
		t.Fatalf("configuredAPIKey() = %q, %v", got, err)
	}
}
