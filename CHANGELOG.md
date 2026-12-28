# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- HTTP server configured by environment variables, with timeouts and graceful shutdown.
- `GET /healthz`, and `GET /readyz`, which reports `503` until sandbox support is added.
- Frontend build skeleton with Vite and TypeScript.
- `make check` and a CI workflow that runs it.
