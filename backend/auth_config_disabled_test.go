package main

import "testing"

func TestValidateAuthConfigDisabledIgnoresCredentials(t *testing.T) {
	if err := validateAuthConfig("broken", "also-broken", true); err != nil {
		t.Fatalf("expected disabled auth to ignore credential values, got %v", err)
	}
}
