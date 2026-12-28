package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr string
	}{
		{name: "defaults", want: Config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo}},
		{
			name: "overrides",
			env:  map[string]string{"PANDARUN_ADDR": "[::1]:9000", "PANDARUN_LOG_LEVEL": "debug"},
			want: Config{Addr: "[::1]:9000", LogLevel: slog.LevelDebug},
		},
		{name: "missing port", env: map[string]string{"PANDARUN_ADDR": "127.0.0.1"}, wantErr: "PANDARUN_ADDR"},
		{name: "missing host", env: map[string]string{"PANDARUN_ADDR": ":8080"}, wantErr: "PANDARUN_ADDR"},
		{name: "zero port", env: map[string]string{"PANDARUN_ADDR": "127.0.0.1:0"}, wantErr: "PANDARUN_ADDR"},
		{name: "port too large", env: map[string]string{"PANDARUN_ADDR": "127.0.0.1:65536"}, wantErr: "PANDARUN_ADDR"},
		{name: "bad log level", env: map[string]string{"PANDARUN_LOG_LEVEL": "loud"}, wantErr: "PANDARUN_LOG_LEVEL"},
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
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
