---
paths:
  - "cmd/**/*.go"
  - "internal/**/*.go"
---

# Architecture rules

`internal/pkg/architecture_test.go` enforces the layering and the constructor rule. Run `go test ./internal/pkg` after adding an import or a constructor. Fix violations in the code; do not loosen the rules to make a change pass without asking.

## Allowed internal dependencies

| Package | May import |
|---------|------------|
| `cmd/solo` | `host` only (not `common`) |
| `cmd/solo-entrypoint` | `entrypoint`, `common/domain` |
| `host/app` | `host`, `common` |
| `host/infra` | `host/infra`, `host/domain`, `common/infra`, `common/domain` |
| `host/domain` | `host/domain`, `common/domain` |
| `entrypoint/app` | `entrypoint`, `common` |
| `entrypoint/infra` | `entrypoint/infra`, `common/infra` (not `common/domain`) |
| `common/app` | `common` |
| `common/infra` | `common/infra`, `common/domain` |
| `common/domain` | `common/domain` |

- `host/app` also has an allow-list of third-party modules. A new external dependency there, including another `charm.land/bubbles/v2` subpackage, must be added to the list in the test.
- When `infra` needs behaviour from `app`, declare an interface in the `infra` package and inject the implementation. Example: `service_definitions.WorkflowRunner`, implemented by `wms.WorkflowRunner`.

## Interfaces and constructors

- Accept interfaces, return concrete types. A `New*` function must not return an interface defined in this module. `Build()`/`Make()` methods on factories may.
- Declare interfaces where they are consumed, not beside the implementation, and keep them to the methods the consumer uses. Examples: `app.Auditor`, `service_definitions.WorkflowExecTracker`.
- Interfaces shared across layers live in `host/domain`: `Project`, `Services`, the repositories and `events.Manager`.

## Wiring

- Inject dependencies through constructors. Object graphs are assembled by hand in the `*Factory` functions in `host/app` and `entrypoint/app`; there is no DI framework.
- Do not add package-level state or `init()`: `gochecknoglobals` and `gochecknoinits` are enabled. `GetEventManagerInstance()` is the one singleton; call it only when wiring, and inject `events.Manager` everywhere else.

## Persistence

- State files are accessed through a `domain.*Repository` interface built on `EntityRepository[T]` and implemented by the generic `repository.JSONFileRepository[T]`, which writes atomically. `Load` returns the zero value and no error when the file is missing, so handle `nil`.
- The audit timeline (`events.jsonl`) is append-only. It is accessed through `domain.TimelineRepository`, implemented by the generic `repository.JSONLinesRepository[T]`. `Load` skips lines it cannot decode and returns no entries when the file is missing.
- Build state paths with the `Project` methods (`ResolveStateDirectory`, `GetServiceMountDirectory`, ...). Never hardcode `.solo`; the directory name is configurable.
