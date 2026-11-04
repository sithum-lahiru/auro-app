package main

import (
	"log/slog"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func complete() map[string]string {
	return map[string]string{
		"AURO_PUBLIC_URL":   "https://auro.northwind.test",
		"AURO_ISSUERS_FILE": "issuers.yaml",
		"DATABASE_URL":      "postgres://auro_registry_login@127.0.0.1:5432/auro",
	}
}

func TestLoadConfigNamesEveryMissingValue(t *testing.T) {
	_, err := loadConfig(env(map[string]string{"AURO_PUBLIC_URL": "http://127.0.0.1:8080"}))
	if err == nil || !strings.Contains(err.Error(), "AURO_ISSUERS_FILE, DATABASE_URL") {
		t.Fatalf("got %v", err)
	}
}

func TestPublicURL(t *testing.T) {
	for _, c := range []struct{ value, want string }{
		{"https://auro.northwind.test", "https://auro.northwind.test"},
		{"https://auro.northwind.test/", "https://auro.northwind.test"},
		{"https://auro.northwind.test:8443", "https://auro.northwind.test:8443"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"http://localhost:5173/", "http://localhost:5173"},
	} {
		vars := complete()
		vars["AURO_PUBLIC_URL"] = c.value
		got, err := loadConfig(env(vars))
		if err != nil || got.publicURL != c.want {
			t.Errorf("%s: got %q, %v, want %q", c.value, got.publicURL, err, c.want)
		}
	}
	for _, value := range []string{
		"http://auro.northwind.test",
		"http://10.0.0.5:8080",
		"auro.northwind.test",
		"ftp://auro.northwind.test",
		"https://auro.northwind.test/console",
		"https://auro.northwind.test/?next=/",
		"https://admin@auro.northwind.test",
	} {
		vars := complete()
		vars["AURO_PUBLIC_URL"] = value
		if _, err := loadConfig(env(vars)); err == nil || !strings.Contains(err.Error(), "AURO_PUBLIC_URL") {
			t.Errorf("%s: got %v, want an error naming AURO_PUBLIC_URL", value, err)
		}
	}
}

func TestNewHandlerStopsOnABadIssuerFile(t *testing.T) {
	vars := complete()
	vars["AURO_ISSUERS_FILE"] = t.TempDir() + "/missing.yaml"
	if _, _, err := newHandler(env(vars), slog.Default()); err == nil || !strings.Contains(err.Error(), "AURO_ISSUERS_FILE") {
		t.Fatalf("got %v, want an error naming AURO_ISSUERS_FILE", err)
	}
}
