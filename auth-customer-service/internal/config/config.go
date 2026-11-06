// Package config reads settings from environment variables (and an optional .env file).
package config

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBTimeout  time.Duration // per-query timeout

	JWTSecret string
	JWTIssuer string // "iss" claim; must be the same in every service
	JWTTTL    time.Duration

	CORSOrigins []string

	// Optional: create this admin account on startup if it does not exist.
	AdminName     string
	AdminEmail    string
	AdminPhone    string
	AdminPassword string
}

// The courier/admin service refuses secrets shorter than this, so we do too.
const minJWTSecretLen = 32

var dbNameRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// Load builds a Config from the environment and validates it.
func Load() (Config, error) {
	c := Config{
		Port:          env("PORT", "8081"),
		DBHost:        env("DB_HOST", "127.0.0.1"),
		DBPort:        env("DB_PORT", "3306"),
		DBUser:        env("DB_USER", "root"),
		DBPassword:    env("DB_PASSWORD", ""),
		DBName:        env("DB_NAME", "package_tracker"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		JWTIssuer:     env("JWT_ISSUER", "package-tracker"),
		CORSOrigins:   splitList(env("CORS_ALLOWED_ORIGINS", "http://localhost:4200")),
		AdminName:     env("ADMIN_NAME", "Admin"),
		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		AdminPhone:    env("ADMIN_PHONE", "01000000000"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}

	var err error
	if c.DBTimeout, err = durationEnv("DB_TIMEOUT_SECONDS", 5, time.Second); err != nil {
		return Config{}, err
	}
	if c.JWTTTL, err = durationEnv("JWT_TTL_HOURS", 24, time.Hour); err != nil {
		return Config{}, err
	}

	if len(c.JWTSecret) < minJWTSecretLen {
		return Config{}, fmt.Errorf("JWT_SECRET must be set and at least %d characters long "+
			"(copy .env.example to .env; every service must use the same secret)", minJWTSecretLen)
	}
	if !dbNameRe.MatchString(c.DBName) {
		return Config{}, fmt.Errorf("DB_NAME may only contain letters, digits and underscores")
	}
	if _, err := strconv.Atoi(c.Port); err != nil {
		return Config{}, fmt.Errorf("PORT must be a number, got %q", c.Port)
	}
	return c, nil
}

// LoadDotEnv sets environment variables from a KEY=VALUE file. Variables that
// are already set in the environment win. A missing file is not an error.
func LoadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		if _, set := os.LookupEnv(key); !set && key != "" {
			_ = os.Setenv(key, value)
		}
	}
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func durationEnv(key string, def int, unit time.Duration) (time.Duration, error) {
	raw := env(key, strconv.Itoa(def))
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive whole number, got %q", key, raw)
	}
	return time.Duration(n) * unit, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
