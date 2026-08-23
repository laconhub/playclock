# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-08-23

Initial release.

### Added

- `Timeline`, which reconstructs client-side playback from the send time and duration of each chunk a server streamed, advancing its cursor by `max(cursor, chunk.SentAt) + chunk.Duration` so stalls are reproduced rather than ignored.
- `State` and `StateAt`, reporting whether playback is ongoing, which chunk is playing, how far into it, and how long remains.
- A tail buffer that extends the timeline forward only, covering the transit and client-side buffering the server cannot observe. Inside it playback is reported as ongoing without a position, since the stream has most likely finished.
- `Gaps` and `Stats`, exposing the stalls the reconstruction finds as a measure of whether the generator kept up with realtime.
- `Insert` for producers that hand chunks over out of order.
- Concurrency-safe operation, with no value escaping a method aliasing internal state.
- No dependencies beyond the standard library.

[Unreleased]: https://github.com/laconhub/playclock/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/laconhub/playclock/releases/tag/v0.1.0
