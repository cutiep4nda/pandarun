# Configuration

The server reads environment variables at startup. An unset or empty variable uses its default. An invalid value stops startup with an error.

| Variable | Default | Description |
|---|---|---|
| `PANDARUN_ADDR` | `127.0.0.1:8080` | Listen address as `host:port`. The host is required, so listening on every interface must be explicit. |
| `PANDARUN_LOG_LEVEL` | `info` | Minimum log level: `debug`, `info`, `warn`, or `error`. Logs go to stderr. |
| `PANDARUN_LANGUAGES_FILE` | `configs/languages.json` | Language definitions. A relative path starts at the working directory. |
| `PANDARUN_RUN_CPU_SECONDS` | `3` | CPU time for a run, over all its processes. |
| `PANDARUN_RUN_WALL_SECONDS` | `8` | Elapsed time for a run. |
| `PANDARUN_RUN_MEMORY_MB` | `128` | Memory for a run, including files it writes. |
| `PANDARUN_COMPILE_CPU_SECONDS` | `15` | CPU time for a compilation. |
| `PANDARUN_COMPILE_WALL_SECONDS` | `30` | Elapsed time for a compilation. |
| `PANDARUN_COMPILE_MEMORY_MB` | `512` | Memory for a compilation. |
| `PANDARUN_MAX_PROCESSES` | `32` | Processes and threads per run or compilation. |
| `PANDARUN_MAX_OUTPUT_KB` | `64` | Output kept from stdout and stderr, each. The rest is discarded and the result is marked as truncated. |
| `PANDARUN_MAX_SOURCE_KB` | `64` | Size of the submitted source. |
| `PANDARUN_MAX_STDIN_KB` | `64` | Size of the submitted input. |
| `PANDARUN_WORKERS` | `1` | Programs that may run at once, up to 64. Each one can use the full memory limit. |
| `PANDARUN_QUEUE_LENGTH` | `10` | Requests that may wait for a worker. Further ones get `503`. |
| `PANDARUN_QUEUE_WAIT_SECONDS` | `20` | Longest wait in the queue before a `503`. |
| `PANDARUN_RATE_LIMIT` | `20` | Run requests per minute and client, including rejected ones. |
| `PANDARUN_TRUSTED_PROXIES` | none | Comma-separated addresses or CIDR networks whose `X-Forwarded-For` header is trusted. |
| `PANDARUN_TOKEN` | none | If set, runs need `Authorization: Bearer <token>`. Printable ASCII without spaces. |

## Behind a reverse proxy

- Set `PANDARUN_TRUSTED_PROXIES` to the proxy's address, for example `127.0.0.1`. Otherwise all visitors share one rate limit. List only proxies you control, because a trusted address can claim to be any client.
- The proxy's read timeout must exceed the queue wait plus the compile and run wall times. The defaults add up to 58 seconds, just under nginx's default of 60. Raise the proxy's timeout if you raise any of them.
- A client is one IPv4 address or one IPv6 /64 network.
- The web UI is not compressed by Pandarun. Turn on compression for JavaScript and CSS in the proxy; it cuts the first page load from about 320 KB to 105 KB.

The rate limit uses windows of one minute, so a client can briefly send up to twice the limit when a new window starts.

## Languages

Each entry in the languages file has these fields. Unknown fields are rejected.

| Field | Description |
|---|---|
| `id` | Lowercase letters, digits, `-` and `_`. |
| `name` | Display name. |
| `version_command` | Prints the toolchain version. It runs in the sandbox at startup. If it fails, a warning is logged and the language is disabled. |
| `source_file` | File name for the submitted code. `program` and `stdin` are reserved. |
| `compile` | Optional. Must create a single file named `program`, at most 32 MB. |
| `run` | Runs the source file, or `./program` if there is a `compile` command. |
| `limits` | Optional: `cpu_seconds`, `wall_seconds`, `memory_mb`, `processes`. These apply to the run and may only lower the global limits. |

Commands are argument arrays, not shell strings, and start with an absolute path. They run in `/box` with `PATH`, `HOME`, and `LANG` set. Only `program` is copied from the compile sandbox to the run sandbox.

Programs can read the host's `/usr`, `/bin`, `/lib`, and `/lib64`. Do not keep secrets there, including in `/usr/local/etc`.

## Time and memory

- CPU time counts all processes of the run. Wall time also includes sleeping and waiting.
- Memory is the peak of the whole sandbox, including the language runtime and files the program writes. Compilation is excluded from all values.
- Memory also includes file cache that the run was the first to load, so the same program can report different values. A run right after boot, or after a toolchain update, can report much more. On one laptop (AMD Ryzen 5 6600H), a minimal Node.js program reported about 11 MB normally and 46 MB when the `node` binary was not cached.
- Enforcement is periodic, so a program using several cores can exceed the CPU limit slightly before it is stopped.
