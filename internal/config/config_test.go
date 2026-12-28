package config

import (
	"log/slog"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	defaults := Config{
		Addr:           "127.0.0.1:8080",
		LogLevel:       slog.LevelInfo,
		LanguagesFile:  "configs/languages.json",
		Run:            Limits{CPU: 3 * time.Second, Wall: 8 * time.Second, MemoryKB: 128 << 10, Processes: 32, OutputBytes: 64 << 10},
		Compile:        Limits{CPU: 15 * time.Second, Wall: 30 * time.Second, MemoryKB: 512 << 10, Processes: 32, OutputBytes: 64 << 10},
		Workers:        1,
		QueueLength:    10,
		QueueWait:      20 * time.Second,
		MaxSourceBytes: 64 << 10,
		MaxStdinBytes:  64 << 10,
		RateLimit:      20,
	}
	overridden := defaults
	overridden.Addr = "[::1]:9000"
	overridden.LogLevel = slog.LevelDebug
	overridden.Token = "secret"
	overridden.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("172.17.0.0/16")}
	overridden.Run.MemoryKB = 64 << 10
	overridden.Run.OutputBytes, overridden.Compile.OutputBytes = 1<<10, 1<<10

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr string
	}{
		{name: "defaults", want: defaults},
		{
			name: "overrides",
			env:  map[string]string{"PANDARUN_ADDR": "[::1]:9000", "PANDARUN_LOG_LEVEL": "debug", "PANDARUN_RUN_MEMORY_MB": "64", "PANDARUN_MAX_OUTPUT_KB": "1", "PANDARUN_TOKEN": "secret", "PANDARUN_TRUSTED_PROXIES": "127.0.0.1, 172.17.0.0/16"},
			want: overridden,
		},
		{name: "missing port", env: map[string]string{"PANDARUN_ADDR": "127.0.0.1"}, wantErr: "PANDARUN_ADDR"},
		{name: "missing host", env: map[string]string{"PANDARUN_ADDR": ":8080"}, wantErr: "PANDARUN_ADDR"},
		{name: "zero port", env: map[string]string{"PANDARUN_ADDR": "127.0.0.1:0"}, wantErr: "PANDARUN_ADDR"},
		{name: "port too large", env: map[string]string{"PANDARUN_ADDR": "127.0.0.1:65536"}, wantErr: "PANDARUN_ADDR"},
		{name: "bad log level", env: map[string]string{"PANDARUN_LOG_LEVEL": "loud"}, wantErr: "PANDARUN_LOG_LEVEL"},
		{name: "zero limit", env: map[string]string{"PANDARUN_RUN_CPU_SECONDS": "0"}, wantErr: "PANDARUN_RUN_CPU_SECONDS"},
		{name: "bad proxy", env: map[string]string{"PANDARUN_TRUSTED_PROXIES": "127.0.0.1,nginx"}, wantErr: "PANDARUN_TRUSTED_PROXIES"},
		{name: "bad token", env: map[string]string{"PANDARUN_TOKEN": "two words"}, wantErr: "PANDARUN_TOKEN"},
		{name: "bad limit", env: map[string]string{"PANDARUN_MAX_PROCESSES": "many"}, wantErr: "PANDARUN_MAX_PROCESSES"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(key string) string { return tt.env[key] })
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want one naming %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
