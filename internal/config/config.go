// Package config loads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
)

const defaultAddr = "127.0.0.1:8080"

// Config is the validated server configuration.
type Config struct {
	Addr     string
	LogLevel slog.Level
}

// Load reads the configuration through getenv, normally os.Getenv.
// Unset and empty variables use their defaults.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{Addr: defaultAddr, LogLevel: slog.LevelInfo}

	if v := getenv("PANDARUN_ADDR"); v != "" {
		if err := validateAddr(v); err != nil {
			return Config{}, fmt.Errorf("PANDARUN_ADDR: %w", err)
		}
		cfg.Addr = v
	}
	if v := getenv("PANDARUN_LOG_LEVEL"); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("PANDARUN_LOG_LEVEL: %w", err)
		}
	}
	return cfg, nil
}

func validateAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	// An empty host would silently listen on every interface.
	if host == "" {
		return errors.New("host is required, for example 127.0.0.1:8080")
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return fmt.Errorf("port %q must be a number from 1 to 65535", port)
	}
	return nil
}
