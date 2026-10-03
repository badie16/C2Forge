package config

import (
	"crypto/tls"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Role     string   `yaml:"role"`
	Server   Server   `yaml:"server"`
	Agent    Agent    `yaml:"agent"`
	Security Security `yaml:"security"`
	Logging  Logging  `yaml:"logging"`
}

type Server struct {
	Host           string `yaml:"host"`
	Port           int    `yaml:"port"`
	Transport      string `yaml:"transport"`
	TLSCert        string `yaml:"tls_cert"`
	TLSKey         string `yaml:"tls_key"`
	TLSEnabled     bool   `yaml:"tls_enabled"`
	HeartbeatTTL   int    `yaml:"heartbeat_ttl_seconds"`
	TaskQueueSize  int    `yaml:"task_queue_size"`
	RateLimit      int    `yaml:"rate_limit_per_minute"`
	MetricsEnabled bool   `yaml:"metrics_enabled"`
	MetricsPort    int    `yaml:"metrics_port"`
}

type Agent struct {
	ServerAddr     string `yaml:"server_addr"`
	Transport      string `yaml:"transport"`
	Encoding       string `yaml:"encoding"`
	HeartbeatEvery int    `yaml:"heartbeat_every_seconds"`
	MaxRetries     int    `yaml:"max_retries"`
	InitialBackoff int    `yaml:"initial_backoff_seconds"`
	MaxBackoff     int    `yaml:"max_backoff_seconds"`
	TLSSkipVerify  bool   `yaml:"tls_skip_verify"`
}

type Security struct {
	AuthToken string `yaml:"auth_token"`
}

type Logging struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
	Output string `yaml:"output"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	if c.Role != "agent" && c.Role != "server" {
		return fmt.Errorf("role must be 'agent' or 'server', got %q", c.Role)
	}
	if c.Security.AuthToken == "" {
		return fmt.Errorf("auth_token is required")
	}
	if c.Server.Port <= 0 {
		return fmt.Errorf("server.port must be > 0")
	}
	if c.Role == "agent" {
		if c.Agent.Encoding == "" {
			c.Agent.Encoding = "json"
		}
		if c.Agent.Encoding != "json" && c.Agent.Encoding != "protobuf" {
			return fmt.Errorf("agent.encoding must be 'json' or 'protobuf', got %q", c.Agent.Encoding)
		}
	}
	return nil
}

func (c *Config) TLSConfig() (*tls.Config, error) {
	if !c.Server.TLSEnabled {
		return nil, nil
	}
	cert, err := tls.LoadX509KeyPair(c.Server.TLSCert, c.Server.TLSKey)
	if err != nil {
		return nil, fmt.Errorf("load TLS cert: %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}
