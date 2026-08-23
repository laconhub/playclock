---
name: Bug report
about: Report incorrect behaviour
title: ""
labels: bug
assignees: ""
---

**What happened**

**What you expected**

**Chunk sequence**

The arithmetic is deterministic, so a handful of `Append` calls usually reproduces it:

```go
tl := playclock.New(playclock.WithTailBuffer(0))
tl.Append(start, 100*time.Millisecond)
// ...
```

- Tail buffer in use:
- Instant queried:
- State returned:

**Environment**

- playclock version:
- Go version:
- OS:
