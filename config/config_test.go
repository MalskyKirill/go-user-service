package config

import (
	"os"
	"strings"
	"testing"
)

func clearEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HTTP_ADDR", "RATE_LIMIT", "RATE_BURST", "S3_ENDPOINT",
		"S3_ACCESS_KEY", "S3_SECRET_KEY", "S3_BUCKET", "S3_SECURE",
	} {
		// Setenv restores the original environment when the test ends.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnvironment(t)
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Addr: ":8080", RateLimit: 1000, RateBurst: 100,
		S3Endpoint: "localhost:8333", S3AccessKey: "auditadmin",
		S3SecretKey: "auditsecret123", S3Bucket: "audit-logs",
	}
	if got != want {
		t.Fatalf("Load() = %+v; want %+v", got, want)
	}
}

func TestLoadEnvironment(t *testing.T) {
	clearEnvironment(t)
	for key, value := range map[string]string{
		"HTTP_ADDR": "127.0.0.1:9090", "RATE_LIMIT": "12.5", "RATE_BURST": "7",
		"S3_ENDPOINT": "s3.example.com", "S3_ACCESS_KEY": "access",
		"S3_SECRET_KEY": "secret", "S3_BUCKET": "events", "S3_SECURE": "true",
	} {
		t.Setenv(key, value)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Addr: "127.0.0.1:9090", RateLimit: 12.5, RateBurst: 7,
		S3Endpoint: "s3.example.com", S3AccessKey: "access",
		S3SecretKey: "secret", S3Bucket: "events", S3Secure: true,
	}
	if got != want {
		t.Fatalf("Load() = %+v; want %+v", got, want)
	}
}

func TestLoadRejectsInvalidEnvironment(t *testing.T) {
	for key, values := range map[string][]string{
		"RATE_LIMIT": {"", "0", "-1", "NaN", "+Inf", "-Inf", "1e999", "invalid"},
		"RATE_BURST": {"", "0", "-1", "1.5", "999999999999999999999", "invalid"},
		"S3_SECURE":  {"", "invalid"},
	} {
		for _, value := range values {
			t.Run(key+"/"+value, func(t *testing.T) {
				clearEnvironment(t)
				t.Setenv(key, value)
				if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
					t.Fatalf("Load() error = %v; want an error mentioning %s", err, key)
				}
			})
		}
	}
}
