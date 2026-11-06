package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testSecret has 32+ characters, the minimum the team's services accept.
const testSecret = "a-secret-that-is-long-enough-for-the-team"

func TestLoadDefaultsAndValidation(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.JWTIssuer != "package-tracker" {
		t.Errorf("default issuer = %q", cfg.JWTIssuer)
	}
	if cfg.Port != "8081" || cfg.DBName != "package_tracker" || cfg.JWTTTL != 24*time.Hour ||
		cfg.DBTimeout != 5*time.Second || len(cfg.CORSOrigins) != 1 || cfg.CORSOrigins[0] != "http://localhost:4200" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	bad := map[string]string{
		"JWT_SECRET":         "short",
		"DB_NAME":            "bad-name; DROP DATABASE x",
		"PORT":               "eighty",
		"JWT_TTL_HOURS":      "0",
		"DB_TIMEOUT_SECONDS": "abc",
	}
	for key, value := range bad {
		t.Run(key, func(t *testing.T) {
			t.Setenv("JWT_SECRET", testSecret)
			t.Setenv(key, value)
			if _, err := Load(); err == nil {
				t.Errorf("%s=%q should be rejected", key, value)
			}
		})
	}
}

func TestLoadRejectsSecretShorterThan32Characters(t *testing.T) {
	t.Setenv("JWT_SECRET", "only-31-characters-long-secret!") // 31 characters
	if _, err := Load(); err == nil {
		t.Error("a 31-character JWT_SECRET must be rejected (the other service requires 32)")
	}
	t.Setenv("JWT_SECRET", "exactly-32-characters-long-key!!")
	if _, err := Load(); err != nil {
		t.Errorf("a 32-character JWT_SECRET must be accepted: %v", err)
	}
}

func TestJWTIssuerCanBeConfigured(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	t.Setenv("JWT_ISSUER", "my-team")
	cfg, err := Load()
	if err != nil || cfg.JWTIssuer != "my-team" {
		t.Errorf("issuer = %q, err = %v", cfg.JWTIssuer, err)
	}
}

func TestLoadRequiresJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Error("a missing JWT_SECRET must be an error")
	}
}

func TestCORSOriginList(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:4200 , https://app.example.com ,")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CORSOrigins) != 2 || cfg.CORSOrigins[1] != "https://app.example.com" {
		t.Errorf("origins = %v", cfg.CORSOrigins)
	}
}

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# comment\n\nFOO_TEST_A=plain\nexport FOO_TEST_B=\"quoted value\"\nFOO_TEST_C='single'\nFOO_TEST_KEEP=from-file\nnot a pair\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FOO_TEST_KEEP", "from-env") // already set: must win
	for _, k := range []string{"FOO_TEST_A", "FOO_TEST_B", "FOO_TEST_C"} {
		os.Unsetenv(k)
		t.Cleanup(func() { os.Unsetenv(k) })
	}

	LoadDotEnv(path)

	want := map[string]string{
		"FOO_TEST_A": "plain", "FOO_TEST_B": "quoted value", "FOO_TEST_C": "single", "FOO_TEST_KEEP": "from-env",
	}
	for k, v := range want {
		if got := os.Getenv(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}

	LoadDotEnv(filepath.Join(dir, "does-not-exist")) // must not panic
}
