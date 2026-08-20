Run:

`go test ./internal/retry -run '^TestPublic42ExecutorRespectsContextCancellation$' -v -count=1`

The command must execute TestPublic42ExecutorRespectsContextCancellation and currently fails on the task baseline.
