# Contributing

Use public fixtures or new disposable regtest keys. Run `go test ./...`, `go vet ./...`, the independent vector verifier, and the relevant integration tests before sending changes. Wire changes should update the normative spec, OpenAPI contract, and vectors together. Preserve old vectors when introducing a version. Review all private-key operations and keep relays independent from wallet libraries that handle secrets.
