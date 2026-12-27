---
paths:
  - "internal/pkg/common/domain/wms/**"
  - "internal/pkg/common/infra/grpc/**"
  - "internal/pkg/entrypoint/**"
  - "internal/pkg/host/app/wms/**"
  - "internal/pkg/host/app/project_control*.go"
  - "internal/pkg/host/infra/grpc/**"
  - "cmd/solo-entrypoint/**"
---

# Workflow and gRPC rules

## Once-only semantics

Two separate mechanisms decide whether a workflow is skipped:

- **`*_service` workflows** run in one container per service. The first replica to connect claims the workflow through `WorkflowExecTracker.MarkExecuted`. The trace is saved in the state directory and cleared only on destroy.
- **`first_*_container` workflows** run once per container. The entrypoint records completion in `/solo/container/data/metadata_state.yml` and sends it as gRPC metadata; an interceptor puts it in the request context.

A skipped workflow must still publish `SkippedEvent` and send the complete action. Otherwise the guard waits until it times out.

## Adding or renaming a workflow

1. Update everything in `common/domain/wms/workflow_name.go`: the constant, `WorkflowNames`, `WorkflowNameFromString`, `String`, and the `Is*` predicates if they apply.
2. Trigger it: from `cmd/solo-entrypoint/subcommand/entrypoint.go` if it runs before the container command, or from `project_control_guards.go` through `trigger-event` otherwise.
3. Add it to the `workflowNames` list for the lifecycle method in `project_control.go`, or the guard rejects it as unrecognised.

`wflogs` shows workflows in the order in which they were recorded, not in the order of `WorkflowNames`.

## gRPC

- Service and container identity come from interceptors (the client certificate common name and request metadata), never from message fields.
- Interceptors come in unary and stream variants; keep both in step.
- Change the protocol in `workflow.proto` and run `make protos`. Never edit `*.pb.go`.

## Inside the container

- The entrypoint runs as root. Files it creates on bind mounts must be handed back to the host user (`chownToHostUser`), or Solo cannot remove them from the host.
- Add any new internal environment variable to `isSoloEnvVar` in `common/domain/container/host_user.go`, so it is masked from the service's own process.
- Container paths under `/solo/` are defined by the mounts in `ExportComposeConfiguration`. Change both sides together.
