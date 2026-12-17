package kms

import "testing"

func TestIsRealEnvironment(t *testing.T) {
	for env, want := range map[string]bool{
		"production": true, "PRODUCTION": true, " staging ": true, "prod": true, "live": true,
		"": false, "development": false, "test": false, "local": false,
	} {
		if got := isRealEnvironment(env); got != want {
			t.Errorf("isRealEnvironment(%q) = %v, want %v", env, got, want)
		}
	}
}
