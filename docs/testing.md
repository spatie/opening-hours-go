---
title: Testing
weight: 90
---

Run `go test -race ./...` to execute the tests and examples. Run `go vet ./...` for static checks and `go mod tidy -diff` to check dependency metadata. Format code with `gofmt -w .`.

Run `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...` for additional correctness and idiomatic Go checks.

The tests compare 1,176 cases with PHP-generated fixtures from `spatie/opening-hours` at `afc0eecf115fc4e4f93c0ca6113cdd75e84dcbaf`, reused unchanged from `spatie/opening-hours-rust`. Each case checks open state, date-specific hours, next opening, next closing, previous opening and previous closing. See `testdata/README.md` for provenance.

Additional tests cover custom filters and clocks, metadata ownership, concurrent reads, overlap validation and merging, date ranges, search caps and limits, nanosecond boundaries, schema.org round trips, output locations and both DST transitions.
