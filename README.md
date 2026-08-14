# Quota Ledger

Quota Ledger is an in-memory quota reservation and settlement service. It supports account limits, expiring reservations, commit and cancel operations, atomic reservation batches, and filtered audit history.

Run the HTTP service with `go run ./cmd/quotaledger`. Set `QUOTA_LEDGER_ADDR` to change the default address `127.0.0.1:8080`.

The project uses only the Go standard library. Verify it with `go test ./...`, `go test -race ./...`, `go vet ./...`, and `go build ./...`.
