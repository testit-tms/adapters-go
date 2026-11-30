---
name: sync-storage-go
description: >-
  Sync-storage rules for adapters-go (syncstorage.Runner).
  Use when changing start/stop, ports, keep-alive, wait-completion,
  process detach, Flush/Run teardown, or porting Java sync-storage fixes to Go.
---

# Sync-storage in adapters-go

## Hard rules

- Do **not** finalize test-result status via `PUT /api/v2/testResults/{id}`. Finals = Work X / send-test-result.
- Prefer port bump (`preferred .. +SYNC_STORAGE_PORT_MAX_BUMP`) over fail-fast / silent “no sync-storage” when the preferred port has another `testRunId` or start/register loses a race.
- After `/register`: **keep-alive** every ~25s; stop on `completed` / `CompleteProcessing`. Quiet generic keep-alive 404 (only WARN on `Worker not found`).
- Pin sync-storage **floor** to **0.4.x** with `/keep_alive` + `/health.testRunId` (this branch: `v0.4.3`).
- At download time resolve **latest patch** on the same `major.minor` + channel (`v0.4.3` → `v0.4.4` when published; TMS channel stays on `*-tms-6.0`).
- Touchpoints: `resolveLatest` in `syncstorage/release_resolver.go`.

## Lifecycle

| Concern | Approach |
|---------|----------|
| Spawn | Detached process (Unix `Setsid` / Windows DETACHED_PROCESS) |
| Kill on adapter exit | **No** — leave detached SS alive |
| Wait for Work X | `CompleteProcessing` from `Flush` / `tms.Run` teardown (`/wait-completion`, force fallback) |
| Worker `completed` | Once per process (`sync.Once`); stop keep-alive only — **no** wait-completion mid-run |
| Foreign port / race | Try `port+1` …; cleanup failed spawn; do not silently drop SS when another port is free |

## Touchpoints

- `syncstorage/runner.go`, `syncstorage/client.go`
- `flush.go`, `syncstorage_integration.go`, `test.go`
- Docs: `docs/sync-storage-*.md`
