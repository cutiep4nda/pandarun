<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.svg">
    <img src="docs/assets/banner-light.svg" alt="Pandarun: a small, self-hosted web code runner for old, low-resource hardware" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/cutiep4nda/pandarun/actions/workflows/ci.yml"><img src="https://github.com/cutiep4nda/pandarun/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1d6b3b" alt="License: MIT"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27-1d6b3b" alt="Go 1.27"></a>
  <a href="docs/installation.md#requirements"><img src="https://img.shields.io/badge/platform-Linux%205.19%2B-1d6b3b" alt="Platform: Linux 5.19 or newer"></a>
  <a href="CHANGELOG.md"><img src="https://img.shields.io/badge/status-pre--release-875000" alt="Status: pre-release"></a>
</p>

Pandarun is a web page and an HTTP API for running short, single-file programs on your own Linux machine. You write code, supply its input, and get back the output, the CPU time, and the peak memory.

It is for people who want something like OnlineGDB or OneCompiler on a spare laptop or home server, for a class, a study group, or themselves. It is one Go process with no database, no queue service, and no container per run.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshot-dark.png">
  <img src="docs/assets/screenshot-light.png" alt="The Pandarun page: a C++ program on the left, its input at the top right, and below it the output with CPU time, memory, and wall time">
</picture>

## Features

- **Four languages:** Python, JavaScript (Node.js), C, and C++. More can be added in [a JSON file](docs/configuration.md#languages), without changing Go code.
- **Time and memory for every run**, without counting compilation. Values are also reported when a program fails or is stopped at a limit.
- **Sandboxed execution** with [isolate](https://github.com/ioi/isolate), which was built for programming contests. If the sandbox is not working, Pandarun refuses to run code.
- **Bounded load:** one program at a time and ten waiting by default. Further requests are rejected instead of slowing the host down.
- **Web UI inside the binary:** autosave in the browser, light and dark themes, usable on a phone, and no requests to other sites.
- **HTTP API** with an OpenAPI document, a rate limit per client, and an optional access token.
- **`pandarun doctor`** checks the host and prints a fix for each problem it finds.

## Quick start

You need Linux 5.19 or newer with cgroup v2, Go 1.27.5, and Node.js 22.18 or newer.

**1. Set up the sandbox once.** Pandarun does not run code without isolate, and installing it needs root. Follow [docs/installation.md](docs/installation.md).

**2. Build, check, and start:**

```sh
git clone https://github.com/cutiep4nda/pandarun
cd pandarun
make build
./bin/pandarun doctor
./bin/pandarun
```

Open <http://127.0.0.1:8080>, and press `Ctrl+Enter` or `Cmd+Enter` to run the example.

A language whose toolchain is missing is disabled with a warning. Toolchains must be in a system directory: Node.js installed by nvm in your home directory can build Pandarun, but programs in the sandbox cannot see it.

## Using the API

```sh
curl http://127.0.0.1:8080/api/v1/runs \
  -H 'Content-Type: application/json' \
  -d '{"language": "python", "source": "print(sum(map(int, input().split())))", "stdin": "2 3 5"}'
```

```json
{
  "status": "ok",
  "stdout": "10\n",
  "stderr": "",
  "compile_output": "",
  "exit_code": 0,
  "signal": null,
  "cpu_ms": 23,
  "wall_ms": 24,
  "memory_kb": 3532,
  "truncated": false
}
```

A program that fails still gets HTTP `200`; check `status`. The [API guide](docs/api.md) lists every status and error, and a running server has the full reference at `/api/v1/openapi.json`.

## Configuration

Pandarun reads environment variables at startup. The most useful ones:

| Variable | Default | Purpose |
|---|---|---|
| `PANDARUN_ADDR` | `127.0.0.1:8080` | Listen address |
| `PANDARUN_TOKEN` | none | Require this bearer token for runs |
| `PANDARUN_TRUSTED_PROXIES` | none | Reverse proxies whose `X-Forwarded-For` is trusted |
| `PANDARUN_RATE_LIMIT` | `20` | Runs per minute and client |
| `PANDARUN_WORKERS` | `1` | Programs that may run at once |
| `PANDARUN_QUEUE_LENGTH` | `10` | Requests that may wait |
| `PANDARUN_RUN_CPU_SECONDS` | `3` | CPU time per run |
| `PANDARUN_RUN_WALL_SECONDS` | `8` | Elapsed time per run |
| `PANDARUN_RUN_MEMORY_MB` | `128` | Memory per run |

[docs/configuration.md](docs/configuration.md) has all variables, the language file format, and notes for running behind a reverse proxy.

## How it works

```mermaid
flowchart TB
    client["Browser or API client"]

    subgraph pandarun["pandarun, one Go process"]
        direction LR
        api["Web UI and API<br>validation, rate limit, token"] --> queue["Bounded queue"] --> worker["Worker"]
    end

    subgraph isolate["isolate"]
        direction LR
        compile["Compile sandbox<br>C and C++ only"] -->|"program file"| run["Run sandbox"]
    end

    client <-->|"HTTP"| pandarun
    pandarun <-->|"source and input / output, time, memory"| isolate
```

Compilation and execution use separate sandboxes, so compiler memory does not count toward the result. Both are deleted after the run. Submitted code is neither logged nor kept.

```
cmd/pandarun/        entry point
internal/api/        HTTP handlers, rate limit, OpenAPI document
internal/config/     environment variables and language definitions
internal/doctor/     host checks
internal/queue/      bounded queue
internal/sandbox/    isolate integration
configs/             languages.json
web/                 frontend source and embedding
docs/                guides
```

## Security

Running strangers' code is risky, and a sandbox lowers that risk without removing it.

**What is enforced for every run**

- No network access.
- Limits on CPU time, elapsed time, memory, processes, and output size.
- A new, empty working directory. Home directories, `/etc`, and the server's environment variables are not visible.
- Submitted text is only written to files. It never becomes part of a command.

Tests run hostile programs against the real sandbox, including a fork bomb, memory exhaustion, disk filling, network access, and reading host files. After each one, a normal run must still work.

**What you should know**

- **The sandbox shares the host's kernel.** A kernel vulnerability can defeat it. Do not run Pandarun on a machine that holds sensitive data or services.
- isolate blocks only a few system calls. It relies mainly on Linux namespaces and control groups, not on a strict system call filter.
- isolate is installed setuid root, so a flaw in isolate itself could affect the whole host.
- Programs can read the host's `/usr`, `/bin`, `/lib`, and `/lib64`. Keep secrets out of them, including `/usr/local/etc`.
- Pandarun has no TLS and no user accounts, and the token is off by default. Before opening it beyond your own machine, put it behind a reverse proxy with TLS and set `PANDARUN_TOKEN`.

Please report vulnerabilities [privately on GitHub](https://github.com/cutiep4nda/pandarun/security/advisories/new), not in a public issue.

## Limitations

- Pre-release: there are no published releases, and the API may still change.
- Input is supplied before the run. Interactive programs, multi-file projects, and package installs are not supported.
- Memory includes the language runtime and file cache, so the same program can report different values. [Details](docs/configuration.md#time-and-memory).
- Run only one Pandarun server per host, because all servers use the same sandbox IDs.
- There is no systemd unit or deployment guide yet, and it has not been measured on old hardware so far. On a Ryzen 5 6600H laptop, the server used about 12 MB of resident memory after a few runs, not counting the programs it runs.
- The web UI has only been tested in Chromium.

## Development

`make check` also needs [golangci-lint](https://golangci-lint.run) 2.16.

| Command | What it does |
|---|---|
| `make check` | Formatting, `go vet`, lint, unit tests with the race detector, and the frontend type check, tests, and build |
| `make integration` | Real programs and hostile programs in a real isolate sandbox |
| `make build` | Builds the web UI and the binary into `bin/` |
| `make fmt` | Formats the Go code |

`make -j4 check` runs independent steps in parallel. CI runs `make check`; integration tests need isolate and only run locally. For work on the frontend, see [docs/web-ui.md](docs/web-ui.md#development).

## Contributing

Bug reports and pull requests are welcome. For a larger change, please open an issue first. Before sending a pull request:

- Run `make check`, and `make integration` if you touched the sandbox or the API.
- Add tests for changed behavior, and update `docs/` and `CHANGELOG.md`.
- Use [Conventional Commits](https://www.conventionalcommits.org), such as `fix: reject empty input`.
- Explain why a new dependency is needed. The Go code uses only the standard library.

## License

[MIT](LICENSE)
