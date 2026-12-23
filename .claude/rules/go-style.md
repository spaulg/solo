---
paths:
  - "**/*.go"
---

# Go conventions

- Method receivers are named `t`, whatever the type. Mocks use `m`.
- Imports are in three groups: standard library, third party, then `github.com/spaulg/solo`. Format with `goimports -local github.com/spaulg/solo -w <file>`.
- Package directories use snake_case when they have several words (`event_manager`, `service_definitions`), as do file names. The exception is the `subcommand` directories under `cmd/`, where file names are camelCase (`dumpConfig.go`).
- Prefer one main type per file, with the file named after it.
- Keep cyclomatic complexity at 15 or below (`gocyclo`). Extract methods rather than suppressing the linter.
- Suppress a linter only for a specific rule on a specific line: `// nolint:gosec`.

## Errors

- Wrap with context using `fmt.Errorf("failed to <action>: %w", err)`: lowercase, no trailing punctuation.
- Compare with `errors.Is`/`errors.As`.
- Return errors up to the command layer. `panic` is used only in `solo-entrypoint`, where a failure must abort container start.

## Logging

- Use the injected `*slog.Logger` with a constant message and typed attributes. Never build the message with `fmt.Sprintf`.
  `t.logger.Error("Failed to load workflow meta file", slog.String("path", p), slog.Any("error", err))`
- Attribute keys are snake_case; errors use the key `error`.
- Messages start with a capital letter, unlike error strings.
- Do not add uses of `logrus`. The ones in `domain/compose/project.go` are marked for removal.
