package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kelseyhightower/envconfig"
	"gopkg.in/yaml.v2"
)

type Duration time.Duration

func (d *Duration) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var value string
	if err := unmarshal(&value); err != nil {
		return err
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", value, err)
	}
	*d = Duration(duration)
	return nil
}

type ServerConfig struct {
	Port         int      `yaml:"port" envconfig:"SERVER_PORT"`
	Host         string   `yaml:"host" envconfig:"SERVER_HOST"`
	ReadTimeout  Duration `yaml:"read_timeout"`
	WriteTimeout Duration `yaml:"write_timeout"`
	IdleTimeout  Duration `yaml:"idle_timeout"`
}

type NatsStreamConfig struct {
	Name        string `yaml:"name"`
	SubjectRoot string `yaml:"subjectRoot"`
}

type NatsStreamsConfig struct {
	CDEvents NatsStreamConfig `yaml:"cdevents"`
	DLQ      NatsStreamConfig `yaml:"dlq"`
}

type NatsConfig struct {
	URL      string            `yaml:"url" envconfig:"NATS_URL"`
	Username string            `yaml:"username" envconfig:"NATS_USER"`
	Password string            `yaml:"password" envconfig:"NATS_PASSWORD"`
	Streams  NatsStreamsConfig `yaml:"streams"`
}

type LogConfig struct {
	Level string `yaml:"level" envconfig:"LOG_LEVEL"`
}

type Config struct {
	Log                 LogConfig    `yaml:"log"`
	NATS                NatsConfig   `yaml:"nats"`
	Server              ServerConfig `yaml:"server"`
	ShutdownGracePeriod Duration     `yaml:"shutdownGracePeriod"`
}

func newConfigWithDefaults() *Config {
	return &Config{
		Log: LogConfig{
			Level: "INFO",
		},
		NATS: NatsConfig{
			URL: "http://localhost:4222",
			Streams: NatsStreamsConfig{
				CDEvents: NatsStreamConfig{
					Name:        "CDEVENTS",
					SubjectRoot: "dev.cdevents",
				},
				DLQ: NatsStreamConfig{
					Name:        "DLQ",
					SubjectRoot: "dlq",
				},
			},
		},
		Server: ServerConfig{
			Port:         8080,
			Host:         "0.0.0.0",
			ReadTimeout:  Duration(time.Second * 30),
			WriteTimeout: Duration(time.Second * 60),
			IdleTimeout:  Duration(time.Second * 90),
		},
		ShutdownGracePeriod: Duration(time.Second * 25),
	}
}

func Load(path string) (*Config, error) {
	cfg := newConfigWithDefaults()

	if path != "" {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, err
		}

		if err := yaml.UnmarshalStrict(data, cfg); err != nil {
			return nil, err
		}
	}

	if err := envconfig.Process("", cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
