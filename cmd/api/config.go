// Configuration
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.yaml.in/yaml/v4"
)

type config struct {
	HTTP     httpConfig     `yaml:"http"`
	Database databaseConfig `yaml:"database"`
	JWT      jwtConfig      `yaml:"-"` // only from environment variables
	Log      logConfig      `yaml:"log"`
}

type httpConfig struct {
	Addr            string        `yaml:"addr"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// check returns one error for every setting that is missing or invalid.
func (c httpConfig) check() []error {
	var problems []error
	if c.Addr == "" {
		problems = append(problems, errors.New("http.addr is missing"))
	}
	if c.ReadTimeout <= 0 {
		problems = append(problems, errors.New("http.read_timeout must be more than zero, such as 5s"))
	}
	if c.WriteTimeout <= 0 {
		problems = append(problems, errors.New("http.write_timeout must be more than zero, such as 10s"))
	}
	if c.ShutdownTimeout <= 0 {
		problems = append(problems, errors.New("http.shutdown_timeout must be more than zero, such as 15s"))
	}
	return problems
}

type databaseConfig struct {
	URL            string        `yaml:"-"` // secret, only from DATABASE_URL
	MaxConnections int32         `yaml:"max_connections"`
	QueryTimeout   time.Duration `yaml:"query_timeout"`
}

// check returns one error for every setting that is missing or invalid.
func (c databaseConfig) check() []error {
	var problems []error
	if c.URL == "" {
		problems = append(problems, errors.New("the environment variable DATABASE_URL is missing"))
	}
	if c.MaxConnections <= 0 {
		problems = append(problems, errors.New("database.max_connections must be more than zero"))
	}
	if c.QueryTimeout <= 0 {
		problems = append(problems, errors.New("database.query_timeout must be more than zero, such as 3s"))
	}
	return problems
}

type jwtConfig struct {
	PublicKeyFile string
	Issuer        string
	Audience      string
}

// check returns one error for every setting that is missing.
func (c jwtConfig) check() []error {
	var problems []error
	if c.PublicKeyFile == "" {
		problems = append(problems, errors.New("the environment variable JWT_PUBLIC_KEY_FILE is missing"))
	}
	if c.Issuer == "" {
		problems = append(problems, errors.New("the environment variable JWT_ISSUER is missing"))
	}
	if c.Audience == "" {
		problems = append(problems, errors.New("the environment variable JWT_AUDIENCE is missing"))
	}
	return problems
}

type logConfig struct {
	Level string `yaml:"level"`
}

// slogLevel converts the level name to the type the logger needs.
func (c logConfig) slogLevel() (slog.Level, error) {
	switch c.Level {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("log.level must be debug, info, warn or error, but is %q", c.Level)
	}
}

// loadConfig reads the file at path, then applies the environment variables,
// which win over the file. The returned error lists every problem found.
func loadConfig(path string) (config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return config{}, fmt.Errorf("read configuration: %w", err)
	}

	var cfg config
	var problems []error

	if err := yaml.Load(data, &cfg, yaml.WithKnownFields()); err != nil {
		err = fmt.Errorf("%s: %w", path, err)

		// If the file is not valid YAML, nothing was read, so stop here.
		// For smaller problems, such as an unknown setting, keep going and
		// list everything that is wrong.
		var loadErrs *yaml.LoadErrors
		if !errors.As(err, &loadErrs) {
			return config{}, err
		}
		problems = append(problems, err)
	}

	cfg.Database.URL = os.Getenv("DATABASE_URL")
	cfg.JWT.PublicKeyFile = os.Getenv("JWT_PUBLIC_KEY_FILE")
	cfg.JWT.Issuer = os.Getenv("JWT_ISSUER")
	cfg.JWT.Audience = os.Getenv("JWT_AUDIENCE")
	if level := os.Getenv("LOG_LEVEL"); level != "" {
		cfg.Log.Level = level
	}

	problems = append(problems, cfg.HTTP.check()...)
	problems = append(problems, cfg.Database.check()...)
	problems = append(problems, cfg.JWT.check()...)
	if _, err := cfg.Log.slogLevel(); err != nil {
		problems = append(problems, err)
	}

	if len(problems) > 0 {
		return config{}, errors.Join(problems...)
	}
	return cfg, nil
}
