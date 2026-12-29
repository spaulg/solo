---
paths:
  - "cmd/**/*.go"
---

# CLI command conventions

- One file per command in `subcommand/`, exposing a constructor that takes the context and returns `*cobra.Command`. Register it in `root.go` under the matching group: `lifecycle`, `tooling` or `config`.
- Commands stay thin: parse flags, build the control object through its `app.*Factory`, call one method. Lifecycle commands, except `clean`, pass that method to `showProgress` instead, which runs it while showing its progress. Logic belongs in `internal/pkg/host/app`.
- Return errors from `RunE`; `Execute` prints them and sets the exit code.
- Flags are bound to variables local to the constructor, not package variables.

For `solo` commands:

- Config and project load failures surface only if the command opts in. A command that uses `soloCtx.Config` needs the `RequireConfigLoadSuccessAnnotation`; one that uses `soloCtx.Project` needs both that and `RequireProjectLoadSuccessAnnotation`. The project check is skipped without the config one.
- Wrap `RunE` in `soloCtx.ProtectWithLock` when the command changes project state. It takes a lock in the state directory, so it needs a loaded project.
- Apply profiles in `PreRunE` with `soloCtx.Project.ReloadWithProfiles`; `[]string{"*"}` selects every service.
- Destructive commands prompt with `confirm()` in `PreRunE` and offer `--yes`/`-y` to skip it. Declining returns `ErrUserAbortedCommand`, which exits 0 silently.
