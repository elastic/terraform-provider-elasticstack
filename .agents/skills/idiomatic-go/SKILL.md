---
name: idiomatic-go
description: Checklist for reviewing Go code in this Terraform provider. Use when reviewing a pull request or diff that changes .go files.
---

# Idiomatic Go review checklist

Sources: `dev-docs/high-level/coding-standards.md` (Effective Go, Code Review Comments, Google Go style).
Report an item only when the diff breaks it and you can state the input and the wrong result.

- **Errors**: wrap with context, `fmt.Errorf("reading %s: %w", id, err)`. Never drop an error
  (`_ = f()`), never compare with `==` where `errors.Is`/`errors.As` is needed, never log and also
  return the same error.
- **Nil and zero values**: generated clients (`generated/kbapi`, go-elasticsearch) return pointer
  fields, and `JSON200`/`Body` is nil on a non-200 response. Check the status and the pointer before
  dereferencing. Wrong: `*resp.JSON200.Name`. Right: check `resp.JSON200 != nil && resp.JSON200.Name != nil`.
- **Maps and slices**: writing to a nil map panics; reading a missing key gives the zero value, which
  may be a valid value. Use `v, ok := m[k]` when absence matters.
- **No panics** in provider code: no `panic`, no unchecked type assertion (`x.(T)`), no `must`
  helpers on user input. Return an error or a diagnostic.
- **Context**: pass the caller's `ctx` down to every client call; do not store it in a struct; do not
  use `context.Background()` inside a request path.
- **Concurrency**: no goroutine without a way to stop and wait for it; no shared map or slice written
  without a lock; loop variables are not captured by a goroutine that outlives the iteration.
- **Naming and API**: exported names have doc comments, no stutter (`user.UserID`), accept interfaces
  and return concrete types, no new code in the shared `utils` package when it belongs next to its caller.
