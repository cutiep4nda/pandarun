# API

The full reference is the OpenAPI document served at `/api/v1/openapi.json`.

| Endpoint | Purpose |
|---|---|
| `POST /api/v1/runs` | Run a program and wait for the result. |
| `GET /api/v1/languages` | List the languages that work on this server, with versions, source file names, and run limits. |
| `GET /healthz` | The process is alive. |
| `GET /readyz` | The sandbox is usable. |

## Run a program

```sh
curl http://127.0.0.1:8080/api/v1/runs \
  -H 'Content-Type: application/json' \
  -d '{"language": "python", "source": "print(input())", "stdin": "hello"}'
```

If the server has a token, add `-H 'Authorization: Bearer <token>'`.

The answer is `200` whenever the request was accepted, even if the program failed. Check `status`:

| Status | Meaning |
|---|---|
| `ok` | The program exited with code 0. |
| `compile_error` | Compilation failed; see `compile_output`. Time and memory are `null`. |
| `runtime_error` | The program exited with another code or was ended by a signal. |
| `time_limit`, `memory_limit` | The program was stopped at a limit. Time and memory show use up to that point. |
| `internal_error` | The sandbox failed. The server log has the details. |

See [configuration](configuration.md#time-and-memory) for what the time and memory values include.

## Errors

Rejected requests get `{"error": {"code", "message"}}`:

| HTTP status | Codes |
|---|---|
| 400 | `invalid_request`, `unknown_language` |
| 401 | `unauthorized` |
| 413 | `too_large` |
| 429 | `rate_limited`, with `Retry-After` |
| 503 | `queue_full`, with `Retry-After`; `sandbox_unavailable`; `shutting_down` |

Unknown paths and wrong methods get a plain text `404` or `405`.

Closing the connection cancels the run.
