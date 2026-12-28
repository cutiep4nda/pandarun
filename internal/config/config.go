// Package config loads the server configuration and the language definitions.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Limits bounds one sandboxed command.
type Limits struct {
	CPU       time.Duration
	Wall      time.Duration
	MemoryKB  int
	Processes int
	// OutputBytes applies to stdout and stderr separately.
	OutputBytes int
}

// Config is the validated server configuration.
type Config struct {
	Addr          string
	LogLevel      slog.Level
	LanguagesFile string
	Run           Limits
	Compile       Limits
	// Workers is the number of programs that may run at once.
	Workers        int
	QueueLength    int
	QueueWait      time.Duration
	MaxSourceBytes int
	MaxStdinBytes  int
	// RateLimit is the number of run requests per minute and client.
	RateLimit      int
	TrustedProxies []netip.Prefix
	// Token protects the run endpoint. Empty disables the check.
	Token string
}

// Load reads the configuration through getenv, normally os.Getenv.
// Unset and empty variables use their defaults.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Addr:          "127.0.0.1:8080",
		LogLevel:      slog.LevelInfo,
		LanguagesFile: "configs/languages.json",
	}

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
	if v := getenv("PANDARUN_LANGUAGES_FILE"); v != "" {
		cfg.LanguagesFile = v
	}

	var err error
	number := func(key string, fallback, maximum int) int {
		v := getenv(key)
		if v == "" {
			return fallback
		}
		n, convErr := strconv.Atoi(v)
		if convErr != nil || n < 1 || n > maximum {
			err = errors.Join(err, fmt.Errorf("%s: %q must be a whole number from 1 to %d", key, v, maximum))
		}
		return n
	}
	seconds := func(key string, fallback int) time.Duration {
		return time.Duration(number(key, fallback, 3600)) * time.Second
	}
	megabytes := func(key string, fallback int) int {
		return number(key, fallback, 1<<20) * 1024
	}
	processes := number("PANDARUN_MAX_PROCESSES", 32, 10000)
	outputBytes := number("PANDARUN_MAX_OUTPUT_KB", 64, 1<<20) * 1024
	cfg.Run = Limits{
		CPU:         seconds("PANDARUN_RUN_CPU_SECONDS", 3),
		Wall:        seconds("PANDARUN_RUN_WALL_SECONDS", 8),
		MemoryKB:    megabytes("PANDARUN_RUN_MEMORY_MB", 128),
		Processes:   processes,
		OutputBytes: outputBytes,
	}
	cfg.Compile = Limits{
		CPU:         seconds("PANDARUN_COMPILE_CPU_SECONDS", 15),
		Wall:        seconds("PANDARUN_COMPILE_WALL_SECONDS", 30),
		MemoryKB:    megabytes("PANDARUN_COMPILE_MEMORY_MB", 512),
		Processes:   processes,
		OutputBytes: outputBytes,
	}
	cfg.Workers = number("PANDARUN_WORKERS", 1, 64)
	cfg.QueueLength = number("PANDARUN_QUEUE_LENGTH", 10, 10000)
	cfg.QueueWait = seconds("PANDARUN_QUEUE_WAIT_SECONDS", 20)
	cfg.MaxSourceBytes = number("PANDARUN_MAX_SOURCE_KB", 64, 1<<14) * 1024
	cfg.MaxStdinBytes = number("PANDARUN_MAX_STDIN_KB", 64, 1<<14) * 1024
	cfg.RateLimit = number("PANDARUN_RATE_LIMIT", 20, 1_000_000)
	if err != nil {
		return Config{}, err
	}

	if v := getenv("PANDARUN_TRUSTED_PROXIES"); v != "" {
		if cfg.TrustedProxies, err = parseProxies(v); err != nil {
			return Config{}, fmt.Errorf("PANDARUN_TRUSTED_PROXIES: %w", err)
		}
	}
	cfg.Token = getenv("PANDARUN_TOKEN")
	// The error must not repeat the token.
	if strings.ContainsFunc(cfg.Token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return Config{}, errors.New("PANDARUN_TOKEN: only printable ASCII without spaces is allowed")
	}
	return cfg, nil
}

// parseProxies parses a comma-separated list of addresses and CIDR networks.
func parseProxies(list string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(item)
		if addr, err := netip.ParseAddr(item); err == nil {
			addr = addr.Unmap()
			proxies = append(proxies, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, fmt.Errorf("%q is not an address or CIDR network", item)
		}
		proxies = append(proxies, prefix)
	}
	return proxies, nil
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
