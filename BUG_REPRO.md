Run:

`go test ./internal/retry -run '^TestPublic16ExecutorStopsOnPermanentError$' -v -count=1`

The command must execute TestPublic16ExecutorStopsOnPermanentError and currently fails on the task baseline.
