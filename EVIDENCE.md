# Evidence — batch 42 cancel-signal propagation fix

Repro batch string: `ea71a6c4281e7367e34b`
Repro test (from `BUG_REPRO.md`):

```
go test ./internal/retry -run '^TestPublic42ExecutorRespectsContextCancellation$' -v -count=1
```

Full package (regression check):

```
go test ./internal/retry/ -v -count=1
# or: make test
```

## Root cause

`internal/retry/executor.go`, `Executor.Run`, had an **inverted** cancellation
guard between the failed attempt and the backoff sleep:

```go
// BUGGY (baseline)
backoff := e.policy.NextBackoff(attempt - 1)
lastBackoff = backoff
if err := ctx.Err(); err == nil || attempt < 0 {
    return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: err}
}
```

`attempt` starts at 1 and only increments, so `attempt < 0` is always false
(dead clause). With `err == nil` as the real trigger, the branch fired exactly
when the context was **not** cancelled, returning `Err: nil` (a spurious
"success") and skipping the backoff/retry entirely. Conversely, when the
context **was** cancelled (`err != nil`), the branch was skipped and execution
fell through to `sleeper.Sleep`. With `NoSleepSleeper` (used by the tests and
by any caller that doesn't actually block), `Sleep` returns `nil`, so the loop
kept spinning until the policy was exhausted, returning
`retry: exhausted after N attempts: fail` instead of `context.Canceled`.

Two symptoms from ops map onto this one defect:

- **"取消信号没有传到退避循环"** — the cancel signal never reached the backoff
  loop: on cancel the executor ignored `ctx.Err()` and kept retrying.
- **"请求日志与任务结果对不上"** — the outcome disagreed with the request: a
  cancelled run reported either spurious success (`Err == nil`) or an
  "exhausted" error rather than the cancellation error, so callers' task
  results/logs did not match what actually happened.

## Fix

```go
// FIXED
backoff := e.policy.NextBackoff(attempt - 1)
lastBackoff = backoff
if err := ctx.Err(); err != nil {
    return Outcome{Attempts: attempt, LastBackoff: lastBackoff, Err: err}
}
```

Now, after a failed attempt, if the context is already cancelled we surface the
cancellation error immediately instead of sleeping and retrying. The dead
`|| attempt < 0` clause is removed.

## Execution traces

### TestPublic42ExecutorRespectsContextCancellation (the reported repro)

Policy: `MaxAttempts=10`, `NoSleepSleeper`, `ctx` cancelled right after the
goroutine starts; `op` always returns `errors.New("fail")`.

Before fix (FAIL):
```
attempt=1: fail -> ShouldContinue(1)=true -> ctx.Err()=context.Canceled
           -> (err==nil || attempt<0) = (false || false) = false -> skip
           -> Sleep(NoSleep)=nil -> loop
... repeats, never observes the cancel ...
attempt=10: fail -> ShouldContinue(10)=false -> return "exhausted after 10 attempts: fail"
assert.ErrorIs(out.Err, context.Canceled)  -> FAIL (got "exhausted...")
```

After fix (PASS):
```
attempt=1: fail -> ShouldContinue(1)=true -> ctx.Err()=context.Canceled
           -> (err != nil) = true -> return Outcome{Err: context.Canceled}
assert.ErrorIs(out.Err, context.Canceled)  -> PASS
```

(If the cancel lands between iterations, the next iteration's `ctx.Err()` check
observes it; the 2s test timeout and the cheap NoSleep spin make the observation
window effectively instant.)

### Regression traces (all internal/retry tests)

| Test | Before fix | After fix |
| --- | --- | --- |
| TestExecutorSucceedsOnFirstAttempt | PASS | PASS |
| TestExecutorRetriesUntilSuccess | FAIL (spurious Err==nil @ attempt 1) | PASS (retries to attempt 3) |
| TestExecutorExhaustsAttempts | FAIL (spurious Err==nil @ attempt 1) | PASS ("exhausted after 3 attempts") |
| TestExecutorStopsOnPermanentError | PASS | PASS |
| TestExecutorRespectsContextCancellation | FAIL ("exhausted" not Canceled) | PASS (context.Canceled) |
| TestExecutorBackoffRecorded | FAIL (Succeeded()==true) | PASS (LastBackoff>0, not succeeded) |
| TestSystemSleeperRespectsContext | PASS | PASS |
| TestSystemSleeperCompletes | PASS | PASS |
| TestRunFuncReturnsErrorOnly | FAIL (Err==nil) | PASS ("exhausted") |
| TestPublic42ExecutorRespectsContextCancellation | FAIL | PASS |

The bug broke 6 of 10 retry tests; only the public-42 one was called out in
`BUG_REPRO.md` because it is the batch-42 ops repro. The single-line fix turns
all of them green.

## Blast radius

`grep` confirms `retry.Executor.Run` / `RunFunc` has **no non-test callers** in
this repo (the `CallbackService` only uses `retry.Policy.NextBackoff`). The
executor is a library component, so the defect is contained to the retry package
and its tests; no production wiring depends on the old behavior.
