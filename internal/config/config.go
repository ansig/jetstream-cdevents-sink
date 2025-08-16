package config

import (
	"os"
	"path/filepath"
	"time"

	"github.com/kelseyhightower/envconfig"
	"gopkg.in/yaml.v2"
)

type ServerConfig struct {
	Port         int           `yaml:"port" envconfig:"SERVER_PORT"`
	Host         string        `yaml:"host" envconfig:"SERVER_HOST"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	IdleTimeout  time.Duration `yaml:"idle_timeout"`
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
	URL     string            `yaml:"url" envconfig:"NATS_URL"`
	Streams NatsStreamsConfig `yaml:"streams"`
}

type LogConfig struct {
	Level string `yaml:"level" envconfig:"LOG_LEVEL"`
}

type Config struct {
	Log                 LogConfig     `yaml:"log"`
	NATS                NatsConfig    `yaml:"nats"`
	Server              ServerConfig  `yaml:"server"`
	ShutdownGracePeriod time.Duration `yaml:"shutdownGracePeriod"`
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
					Name:        "invalid-message-channel",
					SubjectRoot: "dlq",
				},
			},
		},
		Server: ServerConfig{
			Port:         8080,
			Host:         "localhost",
			ReadTimeout:  time.Second * 30,
			WriteTimeout: time.Second * 60,
			IdleTimeout:  time.Second * 90,
		},
		ShutdownGracePeriod: time.Second * 25,
	}
}

func Load(path string) (*Config, error) {
	cfg := newConfigWithDefaults()

	if path != "" {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, err
		}

		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	}

	if err := envconfig.Process("", cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
