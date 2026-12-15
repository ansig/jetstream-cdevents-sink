package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeConfig(t *testing.T, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadParsesDurationStrings(t *testing.T) {
	path := writeConfig(t, `
server:
  read_timeout: "30s"
  write_timeout: "60s"
  idle_timeout: "90s"
shutdownGracePeriod: "25s"
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := time.Duration(cfg.Server.ReadTimeout), 30*time.Second; got != want {
		t.Errorf("ReadTimeout = %s, want %s", got, want)
	}
	if got, want := time.Duration(cfg.Server.WriteTimeout), 60*time.Second; got != want {
		t.Errorf("WriteTimeout = %s, want %s", got, want)
	}
	if got, want := time.Duration(cfg.Server.IdleTimeout), 90*time.Second; got != want {
		t.Errorf("IdleTimeout = %s, want %s", got, want)
	}
	if got, want := time.Duration(cfg.ShutdownGracePeriod), 25*time.Second; got != want {
		t.Errorf("ShutdownGracePeriod = %s, want %s", got, want)
	}
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("default server host = %q, want %q", cfg.Server.Host, "0.0.0.0")
	}
}

func TestLoadNATSAuthenticationFromEnvironment(t *testing.T) {
	t.Setenv("NATS_USER", "sink-user")
	t.Setenv("NATS_PASSWORD", "sink-password")

	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}

	if got, want := cfg.NATS.Username, "sink-user"; got != want {
		t.Errorf("NATS username = %q, want %q", got, want)
	}
	if got, want := cfg.NATS.Password, "sink-password"; got != want {
		t.Errorf("NATS password = %q, want %q", got, want)
	}
}

func TestFullExampleConfigLoads(t *testing.T) {
	path := filepath.Join("..", "..", "examples", "config", "full.yaml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := cfg.NATS.Streams.DLQ.Name, "DLQ"; got != want {
		t.Errorf("DLQ stream name = %q, want %q", got, want)
	}
	if got, want := time.Duration(cfg.ShutdownGracePeriod), 25*time.Second; got != want {
		t.Errorf("ShutdownGracePeriod = %s, want %s", got, want)
	}
}

func TestLoadRejectsUnknownYAMLFields(t *testing.T) {
	path := writeConfig(t, `
nats:
  streams:
    dql:
      name: DLQ
`)

	if _, err := Load(path); err == nil {
		t.Fatal("Load succeeded with an unknown YAML field")
	}
}

func TestLoadRejectsNumericDuration(t *testing.T) {
	path := writeConfig(t, `
server:
  read_timeout: 30
`)

	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted a numeric duration without units")
	}
}
