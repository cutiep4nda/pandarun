# Configuration

The server reads environment variables at startup. An unset or empty variable uses its default. An invalid value stops startup with an error.

| Variable | Default | Description |
|---|---|---|
| `PANDARUN_ADDR` | `127.0.0.1:8080` | Listen address as `host:port`. The host is required, so listening on every interface must be explicit. |
| `PANDARUN_LOG_LEVEL` | `info` | Minimum log level: `debug`, `info`, `warn`, or `error`. Logs go to stderr. |
