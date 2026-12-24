package main

import (
	"errors"
	"flag"
	"time"
)

type config struct {
	PrivateKeyFile string
	Issuer         string
	Audience       string
	UserID         string
	Lifetime       time.Duration
}

// loadConfig reads the command-line flags. The returned error lists every
// problem found.
func loadConfig(args []string) (config, error) {
	var cfg config
	flags := flag.NewFlagSet("token", flag.ExitOnError)
	flags.StringVar(&cfg.PrivateKeyFile, "key", "", "file with the private key")
	flags.StringVar(&cfg.Issuer, "issuer", "", "who issues the token")
	flags.StringVar(&cfg.Audience, "audience", "", "who the token is for")
	flags.StringVar(&cfg.UserID, "user", "", "user ID in the token")
	flags.DurationVar(&cfg.Lifetime, "lifetime", time.Hour, "how long the token is valid")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}

	var problems []error
	if cfg.PrivateKeyFile == "" {
		problems = append(problems, errors.New("-key is missing"))
	}
	if cfg.Issuer == "" {
		problems = append(problems, errors.New("-issuer is missing"))
	}
	if cfg.Audience == "" {
		problems = append(problems, errors.New("-audience is missing"))
	}
	if cfg.UserID == "" {
		problems = append(problems, errors.New("-user is missing"))
	}
	if cfg.Lifetime <= 0 {
		problems = append(problems, errors.New("-lifetime must be more than zero, such as 1h"))
	}
	if len(problems) > 0 {
		return config{}, errors.Join(problems...)
	}
	return cfg, nil
}
