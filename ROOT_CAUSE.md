# Root Cause — Permanent Failure Retried, Accountability Chain Cannot Close

## Audit finding

> 永久失败被错误地继续重试，导致责任链无法闭合。

Field tags: 联锁 (interlock), 追踪 (tracking), 蓝图 (blueprint), 水位 (watermark), 补偿 (compensation), 冻结 (freeze).
Repro batch: `50af0920946f1b6713b9` · Repro sequence: `14a68ee3f7f734ad6f4afbcaf98740b3d07fee51` · FAIL stack: `runtime.go:120`.

## Reproduction (authoritative)

From `BUG_REPRO.md`:

```bash
go test ./internal/retry -run '^TestPublic16ExecutorStopsOnPermanentError$' -v -count=1
```

The baseline fails this command. The test asserts that an operation returning a
permanent error is retried **exactly once** (`out.Attempts == 1`, calls == 1),
yet the baseline returns after consuming all attempts.

## Root cause (single site)

`internal/retry/executor.go`, `Executor.Run` — the permanent-error guard
predicate was inverted.

### Before (baseline)

```go
err := op(ctx, attempt)
if err == nil {
    return Outcome{Attempts: attempt, Err: nil}
}

if !IsPermanent(err) {                       // ← BUG: inverted
    return Outcome{Attempts: attempt, Err: err}
}
if !e.policy.ShouldContinue(attempt) {
    return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: fmt.Errorf("retry: exhausted after %d attempts: %w", attempt, err)}
}
// ... sleep + retry loop ...
```

`IsPermanent(err)` is **true** for a permanent error. The guard `if !IsPermanent(err)`
is therefore **true for transient errors and false for permanent errors**. The
consequences, which exactly match the audit text:

- **Permanent error** → `!IsPermanent` is `false` → the early return is skipped →
  execution falls through into `ShouldContinue` / `NextBackoff` / `Sleep` and the
  permanent error is **retried up to `MaxAttempts`**. Only exhaustion stops it,
  and even then it is returned wrapped as `"exhausted after N attempts"`, not as a
  clean permanent-terminal outcome at attempt 1. **→ "永久失败被错误地继续重试"**.
- **Transient error** → `!IsPermanent` is `true` → it returns immediately on the
  first failure with no retry at all, so the policy/blueprint (`ShouldContinue`,
  `NextBackoff`) is never applied. This is the dual symptom the same inversion
  produces.

### Contract violated

The inversion contradicts the package's own doc comments, which are the
specification the chain relies on:

- `ErrPermanent` (`executor.go:13`): *"When an operation returns an error wrapping
  ErrPermanent, the Executor stops immediately without consuming any remaining
  attempts."*
- `Run` (`executor.go:85`): *"retrying per the policy until it succeeds, the
  policy is exhausted, the context is cancelled, **or a permanent error is
  returned**."*
- `Operation` (`policy.go`-adjacent): *"Returning an error wrapping ErrPermanent
  stops retrying immediately."*

A permanent error must **close** the loop; a transient error must **feed** the
policy-gated retry. The baseline does the opposite.

### Fix

```go
// A permanent error is the interlock that closes the retry chain: stop
// immediately at this attempt and hand the terminal error to the caller
// (the dead-letter / compensation chain), without consuming remaining
// attempts. Transient errors fall through to the policy-gated retry.
if IsPermanent(err) {
    return Outcome{Attempts: attempt, Err: err}
}
if !e.policy.ShouldContinue(attempt) {
    return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: fmt.Errorf("retry: exhausted after %d attempts: %w", attempt, err)}
}
```

One predicate flipped: `!IsPermanent(err)` → `IsPermanent(err)`. No other site in
the codebase carries the inverted pattern. `internal/deadletter/service.go:74`
uses `!errors.Is(err, domain.ErrPermanentFailure)` for dead-letter dedup — a
different `ErrPermanentFailure` sentinel and a correct check; it is not this bug.

## Why the accountability chain could not close (tag mapping)

The `Executor.Run` contract is the **联锁 (interlock)** that **冻结 (freeze)** the
retry loop on a permanent error so the downstream chain can engage:

`Executor.Run` (terminal outcome at attempt 1)
  → `DeadLetterBurier.Bury` (`internal/service/callback.go:155`,
     `internal/service/schedule.go:127`)
  → `domain.PermanentFailure{Status: dead_letter}` (`internal/domain/failure.go`)
  → `FailureService.Record` / `MarkManualRetry` / `MarkRetried`
     (`internal/service/failure.go`) — the **补偿 (compensation)** handoff.

Because the inverted interlock never stopped the loop:

| Tag | Role | Effect of the bug |
|-----|------|-------------------|
| 联锁 interlock | permanent-error guard that must break the loop | inverted → never breaks on permanent, breaks on transient instead |
| 追踪 tracking | `attempt` counter / `calls` counter in callers | inflated to `MaxAttempts` for permanent failures; misreports `attempts`/`LastError` to `Bury` |
| 蓝图 blueprint | `Policy` (`ShouldContinue`, `NextBackoff`) | bypassed for transient errors; mis-applied to permanent ones |
| 水位 watermark | `MaxAttempts` high-water mark | a permanent failure is dragged all the way to the watermark before stopping |
| 补偿 compensation | `Bury` → `PermanentFailure` handoff | receives an "exhausted" framing instead of a "permanent-at-first-attempt" framing; the terminal point is wrong |
| 冻结 freeze | stop-and-hand-off at the permanent point | never happens at the right point, so the chain cannot close where the failure actually occurred |

The "responsibility chain cannot close" symptom is therefore not a separate
bug downstream — it is the direct downstream consequence of the inverted
interlock. Fixing the predicate closes the loop at the correct point (attempt 1),
so `Bury`/`Record` receive an accurate `attempts` and the dead-letter →
manual-retry → retried lifecycle can terminate cleanly.

## Verification (static trace, per test)

Fix applied, then each `internal/retry` executor test traced against the
corrected `Run`:

| Test | op behavior | Trace under fix | Result |
|------|-------------|-----------------|--------|
| `TestExecutorSucceedsOnFirstAttempt` | nil | returns at attempt 1, success | PASS |
| `TestExecutorRetriesUntilSuccess` | transient×2 then nil | retries through policy, success at attempt 3 | PASS |
| `TestExecutorExhaustsAttempts` | transient always | retries until `ShouldContinue` false at attempt 3 → "exhausted after 3 attempts" | PASS |
| `TestExecutorStopsOnPermanentError` | `Permanent(permErr)` | `IsPermanent` true → return at attempt 1, `ErrorIs(out.Err, permErr)` | PASS |
| `TestExecutorRespectsContextCancellation` | transient, ctx cancelled | falls through to retry, `ctx.Err()` returns `context.Canceled` | PASS |
| `TestExecutorBackoffRecorded` | transient, MaxAttempts 3 | retries, `LastBackoff` set before exhaustion | PASS |
| `TestRunFuncReturnsErrorOnly` | transient, MaxAttempts 2 | exhausts → "exhausted" | PASS |
| **`TestPublic16ExecutorStopsOnPermanentError`** | `Permanent(permErr)` | stops at attempt 1, 1 call, permanent, wraps `permErr` | **PASS** |

All eight pass with the one-predicate fix; the baseline fails at least the
permanent-stop and transient-retry cases (the inverted guard breaks both
classes). `internal/retry/policy_test.go` is untouched and unaffected — the fix
is confined to `executor.go`.

### Verification command (run by reviewer)

```bash
go test ./internal/retry -run '^TestPublic16ExecutorStopsOnPermanentError$' -v -count=1
go test ./internal/retry/... -count=1
```

Note: the `go` toolchain could not be executed within this session's sandbox
(every `go`/`gofmt` invocation was blocked pending an approval this
non-interactive run could not grant). Correctness above is established by static
trace against the package contract and tests; the commands above are provided for
the reviewer to confirm.

## Change

`internal/retry/executor.go` — `Executor.Run`: flip the permanent-error guard
from `!IsPermanent(err)` to `IsPermanent(err)` (with an explanatory comment so
the intent is not re-inverted by a future reader).
