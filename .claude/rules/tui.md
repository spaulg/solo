---
paths:
  - "internal/pkg/host/app/bubbletea/**"
---

# Terminal UI rules

Uses Bubble Tea, Bubbles and Lip Gloss v2 from `charm.land/...`, not the v1 `github.com/charmbracelet/...` import paths. `View()` returns `tea.View`, not a string.

- `components/` holds generic, reusable widgets; `models/` holds panes that know about Solo data; `views/` composes panes into a full screen; `layout/` sizes them; `messages/` holds messages passed between panes. Messages private to one model stay in its package.
- Models are value types: `Update` has a value receiver and returns the modified copy. Helpers that change state use a pointer receiver.
- Components take their size from `messages.ComponentSizeMsg`, sent by `layout.Manager`. Only top-level views handle `tea.WindowSizeMsg`.
- Panes do not reference one another; they communicate by returning a `tea.Cmd` that emits a message. Containers forward messages to all children.
- Keyboard focus is held in the shared `layout.ActiveModel`. Ignore key messages unless `IsActive(t.modelID)`.
- Read files inside a `tea.Cmd`, never directly in `Update` or `View`.
- Define key bindings in a `KeyMap` with `DefaultKeyMap()` and styles through `DefaultStyle()`/`DefaultStyles()`. Optional settings use functional options (`WithStyle`).
