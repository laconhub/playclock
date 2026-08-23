# Contributing to playclock

Thanks for taking the time to contribute.

## Getting started

```bash
git clone https://github.com/laconhub/playclock.git
cd playclock
make test
```

Go 1.25 or later is required. The package has no dependencies, and keeping it that way is a goal.

## Development workflow

```bash
make test       # race detector, shuffled order, coverage
make lint       # golangci-lint
make fmt        # gofmt + go vet
make benchmark
make check      # everything CI runs
```

## Before opening a pull request

- `make check` passes.
- New behaviour is covered by tests. Bug fixes include a test that fails without the fix.
- Exported identifiers have doc comments explaining *why* and *when*, not restating the signature.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `docs:`, `test:`, `refactor:`, `perf:`, `chore:`.

## Design constraints

These are load-bearing. A change that weakens one needs a strong argument in the pull request description.

**The cursor takes the later of two times.** `cursor = max(cursor, chunk.SentAt) + chunk.Duration` is the entire reconstruction. Replacing it with a running sum of durations reintroduces the bug the package exists to fix, and the error compounds across a stream rather than staying local.

**The tail buffer only extends forward.** The server's estimate of playback errs early and never late, so a symmetric window would correct an error that cannot occur.

**Playing does not imply a position.** Inside a stall, or inside the tail buffer, `State.Chunk` is nil on purpose. Filling it with a best guess would let callers resume an utterance that already finished. Any change that makes a position always available has to explain what it does about that.

**No dependencies.** The standard library is enough for this problem, and a package this small should not pull anything into a caller's build.

**Timelines stay concurrency-safe.** A streaming goroutine records chunks while another reads state. In particular, nothing that escapes a method may alias the internal slice.

## Reporting bugs

Open an issue with the chunk sequence (send times and durations), the tail buffer in use, the instant you queried, what you expected, and what you got. A failing test case is the ideal report — the arithmetic is deterministic, so a reproduction is usually a handful of `Append` calls.

For anything security-related see [SECURITY.md](SECURITY.md).

## License

Contributions are licensed under the [Apache License 2.0](LICENSE).
