package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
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

func TestAssertionSources(t *testing.T) {
	var buf bytes.Buffer
	newSource, ok := assertionSources(slog.New(slog.NewJSONHandler(&buf, nil)))["azure_vm"]
	if !ok {
		t.Fatal("the registry has no azure_vm source")
	}

	// A cancelled context fails before any request leaves, so this reaches no
	// metadata service, and the failure shows the source is wrapped in Logged.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := newSource("00000000-0000-4000-8000-0000000000c1").Assertion(ctx); err == nil {
		t.Fatal("the source succeeded with a cancelled context")
	}
	if got := buf.String(); !strings.Contains(got, `"msg":"identity.assertion_failed"`) || !strings.Contains(got, `"source":"azure_vm"`) {
		t.Errorf("the failure wasn't logged as azure_vm's identity.assertion_failed:\n%s", got)
	}
}

func TestNewHandlerStopsOnABadIssuerFile(t *testing.T) {
	vars := complete()
	vars["AURO_ISSUERS_FILE"] = t.TempDir() + "/missing.yaml"
	if _, _, err := newHandler(env(vars), slog.Default()); err == nil || !strings.Contains(err.Error(), "AURO_ISSUERS_FILE") {
		t.Fatalf("got %v, want an error naming AURO_ISSUERS_FILE", err)
	}
}

// The bot client is the notifier's Sender, Teller and Updater, or none, so a
// registry with the bot's URL tells the people approvals acted for (AURO-163),
// and updates their approvers' cards (AURO-193). The pool connects lazily, so
// no database is needed.
func TestNewHandlerWiresTheBotAsSenderTellerAndUpdater(t *testing.T) {
	vars := complete()
	vars["AURO_ISSUERS_FILE"] = "../../config/identity/issuers.yaml"
	vars["KEYCLOAK_PUBLIC_URL"] = "http://127.0.0.1:8180"
	vars["KEYCLOAK_AURO_CLIENT_SECRET"] = "northwind-secret"

	out, pool, err := newHandler(env(vars), slog.Default())
	if err != nil {
		t.Fatalf("without the bot's URL: newHandler: %v", err)
	}
	pool.Close()
	if out.notifier.Sender != nil || out.notifier.Teller != nil || out.notifier.Updater != nil {
		t.Errorf("without the bot's URL: Sender, Teller or Updater set, want none")
	}

	vars[botURLEnv] = "http://teams-bot:8080"
	vars[notifyTokenEnv] = "northwind-notify-token"
	out, pool, err = newHandler(env(vars), slog.Default())
	if err != nil {
		t.Fatalf("with the bot's URL: newHandler: %v", err)
	}
	defer pool.Close()
	if out.notifier.Sender == nil || out.notifier.Teller == nil || out.notifier.Updater == nil {
		t.Fatalf("with the bot's URL: Sender set %t, Teller set %t and Updater set %t, want all three", out.notifier.Sender != nil, out.notifier.Teller != nil, out.notifier.Updater != nil)
	}
	if got := out.notifier.Teller.Channel(); got != "teams" {
		t.Errorf("the Teller's channel is %q, want teams", got)
	}
	if got := out.notifier.Updater.Channel(); got != "teams" {
		t.Errorf("the Updater's channel is %q, want teams", got)
	}
}

func TestTheConnectTokenHash(t *testing.T) {
	const hash = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	if got, err := loadConfig(env(complete())); err != nil || got.connectToken != nil {
		t.Errorf("unset: got %v, %v, want no token and no error", got.connectToken, err)
	}
	for _, value := range []string{hash, strings.ToUpper(hash)} {
		vars := complete()
		vars[connectTokenEnv] = value
		got, err := loadConfig(env(vars))
		if err != nil || got.connectToken == nil || got.connectToken[0] != 0x9f || got.connectToken[31] != 0x08 {
			t.Errorf("%s: got %v, %v", value, got.connectToken, err)
		}
	}
	for _, c := range []struct{ name, value string }{
		{"63 hex characters", hash[:63]},
		{"65 hex characters", hash + "a"},
		{"a character that isn't hex", hash[:63] + "g"},
		{"the token rather than its hash", "Kq3v9yNw2xT8rLpB5mHcZ1dFgJ7sUeA4oXiVbQ6tWkY"},
		{"the hash of an empty string", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	} {
		vars := complete()
		vars[connectTokenEnv] = c.value
		_, err := loadConfig(env(vars))
		if err == nil || !strings.Contains(err.Error(), connectTokenEnv) {
			t.Errorf("%s: got %v, want an error naming %s", c.name, err, connectTokenEnv)
		} else if strings.Contains(err.Error(), c.value) || strings.Contains(err.Error(), "'g'") {
			t.Errorf("%s: the error holds the value: %v", c.name, err)
		}
	}
}

func TestTheTeamsBotTokenHashAndInternalAddress(t *testing.T) {
	const hash = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	got, err := loadConfig(env(complete()))
	if err != nil || got.botToken != nil || got.internalAddr != "" {
		t.Errorf("unset: got %v, %q, %v, want no token, no address and no error", got.botToken, got.internalAddr, err)
	}

	vars := complete()
	vars[botTokenEnv], vars[internalAddrEnv] = hash, ":8081"
	got, err = loadConfig(env(vars))
	if err != nil || got.botToken == nil || got.botToken[0] != 0x9f || got.internalAddr != ":8081" {
		t.Errorf("set: got %v, %q, %v", got.botToken, got.internalAddr, err)
	}
	if got.connectToken != nil {
		t.Error("the bot's hash became Connect's too")
	}

	for _, c := range []struct{ name, value string }{
		{"63 hex characters", hash[:63]},
		{"a character that isn't hex", hash[:63] + "g"},
		{"the hash of an empty string", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	} {
		vars := complete()
		vars[botTokenEnv] = c.value
		_, err := loadConfig(env(vars))
		if err == nil || !strings.Contains(err.Error(), botTokenEnv) || strings.Contains(err.Error(), connectTokenEnv) {
			t.Errorf("%s: got %v, want an error naming %s alone", c.name, err, botTokenEnv)
		} else if strings.Contains(err.Error(), c.value) {
			t.Errorf("%s: the error holds the value: %v", c.name, err)
		}
	}
}

// The bot's configuration is checked at start (unit test): a URL without its
// token, or one that isn't http or https, stops the registry before it listens,
// naming the value.
func TestTheTeamsBotURLAndNotifyToken(t *testing.T) {
	if got, err := loadConfig(env(complete())); err != nil || got.botURL != "" || got.notifyToken != "" {
		t.Errorf("unset: got %q, %q, %v, want neither and no error", got.botURL, got.notifyToken, err)
	}

	vars := complete()
	vars[botURLEnv] = "http://teams-bot:8080"
	if _, err := loadConfig(env(vars)); err == nil || !strings.Contains(err.Error(), notifyTokenEnv) {
		t.Errorf("a URL without its token: got %v, want an error naming %s", err, notifyTokenEnv)
	}

	vars[notifyTokenEnv] = "northwind-notify-token"
	got, err := loadConfig(env(vars))
	if err != nil || got.botURL != "http://teams-bot:8080" || got.notifyToken != "northwind-notify-token" {
		t.Errorf("both set: got %q, %q, %v", got.botURL, got.notifyToken, err)
	}

	for _, bad := range []string{"teams-bot:8080", "ftp://teams-bot", "http://", "https://northwind:secret@teams-bot"} {
		vars := complete()
		vars[botURLEnv], vars[notifyTokenEnv] = bad, "northwind-notify-token"
		_, err := loadConfig(env(vars))
		if err == nil || !strings.Contains(err.Error(), botURLEnv) {
			t.Errorf("%s: got %v, want an error naming %s", bad, err, botURLEnv)
		} else if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "northwind-notify-token") {
			t.Errorf("%s: the error holds the value: %v", bad, err)
		} else if strings.Contains(bad, "@") != strings.Contains(err.Error(), "credentials") {
			t.Errorf("%s: got %v, want it to name credentials only when the URL has them", bad, err)
		}
	}
}

func TestTheAuthorizerAddress(t *testing.T) {
	if d, err := decider(env(nil)); d != nil || err != nil {
		t.Errorf("unset gave %v, %v, want no client and no error", d, err)
	}
	if d, err := decider(env(map[string]string{authorizerEnv: "authorizer:9090"})); d == nil || err != nil {
		t.Errorf("set gave %v, %v, want a client, even with nothing listening", d, err)
	}
	if _, err := decider(env(map[string]string{authorizerEnv: "%zz"})); err == nil || !strings.Contains(err.Error(), authorizerEnv) {
		t.Errorf("an address that doesn't parse gave %v, want an error naming %s", err, authorizerEnv)
	}
}

func TestEvidenceDir(t *testing.T) {
	file := t.TempDir() + "/pack.pdf"
	if err := os.WriteFile(file, []byte("%PDF-1.4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, value string
		ok          bool
	}{
		{"unset", "", true},
		{"a directory", t.TempDir(), true},
		{"missing", t.TempDir() + "/missing", false},
		{"a file", file, false},
	} {
		vars := complete()
		vars["AURO_EVIDENCE_DIR"] = c.value
		_, err := loadConfig(env(vars))
		if c.ok != (err == nil) || (err != nil && !strings.Contains(err.Error(), "AURO_EVIDENCE_DIR")) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

// AURO_ORGANISATION_NAME is optional, trimmed, and blank means none (AURO-162).
func TestOrganisationName(t *testing.T) {
	for _, c := range []struct{ value, want string }{
		{"  Northwind Housing Agency ", "Northwind Housing Agency"},
		{"", ""},
		{"   ", ""},
	} {
		vars := complete()
		if c.value != "" {
			vars["AURO_ORGANISATION_NAME"] = c.value
		}
		got, err := loadConfig(env(vars))
		if err != nil {
			t.Fatalf("%q: %v", c.value, err)
		}
		if got.organisationName != c.want {
			t.Errorf("%q: got %q, want %q", c.value, got.organisationName, c.want)
		}
	}
}
