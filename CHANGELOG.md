# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- HTTP server configured by environment variables, with timeouts and graceful shutdown.
- `GET /healthz`, and `GET /readyz`, which reports whether the sandbox is usable.
- Sandboxed execution with isolate, with limits on time, memory, processes, and output.
- Language definitions in `configs/languages.json` for Python, JavaScript, C, and C++.
- `pandarun doctor`, which checks the host requirements.
- `POST /api/v1/runs` and `GET /api/v1/languages`, described by an OpenAPI document at `/api/v1/openapi.json`.
- Bounded run queue, rate limit per client, and optional bearer token.
- Web UI embedded in the binary, with an editor, input, output, and time and memory use. It has light and dark themes and keeps code in the browser.
- Download button that saves the code with the file extension of the selected language, and `source_file` in `GET /api/v1/languages`.
- `make check` and a CI workflow that runs it.
