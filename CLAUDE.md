# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Solo (alpha) wraps Docker Compose to provide containerised development environments. It adds workflow commands that run on container lifecycle events, and project-defined tooling commands. Inspired by lando.dev.

## Commands

| Task | Command |
|------|---------|
| Build both binaries to `.build/output` | `make` |
| Regenerate protobuf code only | `make protos` |
| Run all tests with coverage | `make test` |
| Test one package tree | `make test TEST_FLAGS=./internal/pkg/host/app/wms/...` |
| Run one suite | `go test ./internal/pkg/host/app -run TestProjectControlTestSuite` |
| Run matching suite methods | `go test ./internal/pkg/host/app -run TestProjectControlTestSuite -testify.m TestStart_Succeeds` |
| Lint | `make lint` |
| Coverage report for the last test run | `make cover` |

- `*.pb.go` files are gitignored. On a fresh checkout, or after editing `workflow.proto`, run `make protos` before `go build`, `go test` or `make lint`.
- `make clean` deletes all of `.build`, including test output.
- CI runs `make build`, `make citest`, then golangci-lint (version pinned in `.github/workflows/build.yml`).
- Tool installation is covered in `README.md`. The lefthook pre-commit hook runs `goimports` on staged Go files.

## Architecture

Two binaries cooperate over gRPC:

- **`solo`** (`cmd/solo`, `internal/pkg/host`) is the CLI on the host. It drives `docker compose` and hosts a temporary gRPC server while a lifecycle command runs.
- **`solo-entrypoint`** (`cmd/solo-entrypoint`, `internal/pkg/entrypoint`) is always built for Linux and is bind-mounted into every container as its entrypoint. It is the gRPC client.
- `internal/pkg/common` holds what both share: workflow names, the proto definition and logging.

`host`, `entrypoint` and `common` are each split into `app`, `domain` and `infra` layers (`entrypoint` has no `domain`). The dependency rules are enforced by `internal/pkg/architecture_test.go`; see `.claude/rules/architecture.md`.

### Lifecycle flow (`solo start`)

1. `context.LoadCliContext` loads config, then walks up from the working directory to find `solo.yml`. Load errors are stored on `CliContext`, not returned, so commands that need neither still work.
2. `app.ProjectControlFactory` is the composition root: it wires the repositories, auditor, event manager, orchestrator factory, gRPC server factory and workflow guard factory into `ProjectControl`.
3. `ProjectControl` exports a generated `.solo/docker-compose.yml`. `ExportComposeConfiguration` in `infra/container/docker.go` rewrites each service: entrypoint replaced (the original is prepended to the command), user forced to root, solo mounts and host UID/GID variables added.
4. The mutual TLS gRPC server starts on `workflow.grpc.server_port` (default 0, a random port) and writes its address to `.solo/services_all/provisioner_host`, which containers read.
5. `ComposeUp` runs. Inside each container the entrypoint requests the pre-execute workflows, then `exec`s the real command. The host triggers post-execute, pre-stop and pre-destroy workflows by running `solo-entrypoint trigger-event <name>` in the container.
6. `WorkflowGuard` blocks until every container reports each expected workflow as complete or skipped, or its timeout expires.

The host decides what runs: the container sends a workflow name, and the server streams back one command at a time and receives output and exit codes. Steps are never read inside the container.

### Events

`WorkflowRunner`, `WorkflowGuard` (timeouts) and the Docker orchestrator (progress and errors) publish to `event_manager`, which delivers asynchronously through one buffered channel per subscriber. The subscribers are the auditor, the workflow guard and, while a lifecycle command shows live progress, the `EventForwarder` that feeds the terminal UI. `ProjectControl` calls `eventManager.Wait()` to drain events before the result of a recorded command is saved.

For each recorded command (all lifecycle commands except `clean`), the auditor saves the command, its orchestrator and its result to `event.json`, appends a timeline to `events.jsonl` in the command's audit directory, and writes step output to separate files. `domain.NewTimeline` interprets the timeline for `solo wflogs`; the rules for what is shown, and with which status, belong there and not in the UI.

### Project file and configuration

- `solo.yml` is a Compose file with two extensions: `x-workflows` on services and `x-tools` at the top level (each tool becomes a `solo` subcommand). It is merged over any standard compose and override files alongside it.
- Once `.solo/docker-compose.yml` exists it is loaded **instead of** `solo.yml`, so edits to `solo.yml` have no effect until `solo rebuild` (or `destroy`/`clean`).
- Config is layered, later sources overriding earlier ones: defaults in `host/domain/config.go`, then `~/.solo-config.yml`, then `solo-config.yml` in the project directory.
- `.solo/` is the per-project state directory: CLI logs, audit logs, per-service mounts and certificates, the workflow execution trace and the lock file.

### Running Solo against this repository

The root `solo.yml` runs `examples/symfony-webapp`. The root `solo-config.yml` points the entrypoint at `solo-entrypoint-wrapper.sh`, which uses `go run` inside the container against the mounted source, so entrypoint changes need no rebuild. For that reason `go.mod` states that its `go` version must be the lowest of those used by the host CLI and the example images; do not raise it casually.

## Workflow

- Features go through the spec skills in order: `/spec`, `/spec-plan`, `/spec-tasks`, `/spec-implement`, with documents in `docs/specs/NNN-name/` on a `spec/NNN-name` branch. Bug fixes, dependency bumps and pure refactors do not need a spec.
- `docs/specs/_archive/` holds implemented specs and is deliberately unreadable. Do not try to read its contents.
- Commit subjects are a single imperative sentence with a leading capital and no type prefix, e.g. `Fix issue where a service without workflows triggers a panic`.
