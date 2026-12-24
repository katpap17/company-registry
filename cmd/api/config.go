// Configuration
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"go.yaml.in/yaml/v4"
)

type config struct {
	Log logConfig `yaml:"log"`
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

	if level := os.Getenv("LOG_LEVEL"); level != "" {
		cfg.Log.Level = level
	}

	if _, err := cfg.Log.slogLevel(); err != nil {
		problems = append(problems, err)
	}

	if len(problems) > 0 {
		return config{}, errors.Join(problems...)
	}
	return cfg, nil
}
