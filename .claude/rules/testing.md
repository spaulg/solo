---
paths:
  - "**/*_test.go"
  - "test/**"
---

# Testing conventions

- Every test uses a testify suite. Declare `Test<Subject>TestSuite(t *testing.T)`, which calls `suite.Run`, followed by the `<Subject>TestSuite` struct embedding `suite.Suite`.
- Tests live in the package under test (`package wms`, not `wms_test`).
- The suite receiver is `t`, so assertions read `t.NoError(err)`, `t.Equal(...)`. Pass `t.T()` where a `*testing.T` is needed.
- Create mocks and shared fixtures in `SetupTest`, stored as `mock*` fields on the suite.
- Name methods `Test<Method>_<Scenario>` when a method has several cases, e.g. `TestStart_ComposeUpFails`. Write a method per scenario; the codebase does not use table-driven tests.

## Mocks and fixtures

- Mocks are handwritten with `testify/mock`; there is no generator. They live in `test/mocks`, largely mirroring the `internal/pkg` layout, and are named `Mock<Type>`. When you change an interface, update its mock.
- Check for an existing mock before writing one.
- To assert on logging, use `slog.New(&logging.MockHandler{})` with expectations on `Enabled` and `Handle`.
- Fixtures live in `test/data`; get their paths with `test.GetTestDataFilePath`.
- TUI output is compared with golden files under `testdata/` using `teatest.RequireEqualOutput`. After an intended change, regenerate with `go test <package> -update` and review the diff.
- Tests must not need a running Docker daemon.
