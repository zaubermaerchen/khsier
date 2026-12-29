# khsier

`khsier` is a small stream-boundary observer. It copies stdin to stdout
byte-for-byte and writes lifecycle records as JSONL to stderr by default.
Use `--events-fd` on supported Unix systems to dedicate a separate descriptor
to events. Passthrough data never shares stdout with events.

**khsier** takes its name from *kiseru* (煙管), a traditional Japanese smoking
pipe—a nod to the Unix pipes it observes.

## Install and build

```sh
go install github.com/zaubermaerchen/khsier/cmd/khsier@latest
```

From a checkout:

```sh
go install ./cmd/khsier
go build -o khsier ./cmd/khsier
```

## Download releases

Tagged binaries are available from [GitHub Releases](https://github.com/zaubermaerchen/khsier/releases).
Each release provides seven archives: `linux_amd64`, `linux_arm64`, `linux_armv6`,
`darwin_amd64`, `darwin_arm64`, `windows_amd64`, and `windows_arm64`.
Each archive contains khsier, LICENSE, README, and the reference documentation.

### Verify an immutable release

Release immutability begins with the first release published after v0.9.0. Look for
the **Immutable** label on GitHub. For a labeled release, use the GitHub CLI
to verify the release and the files you downloaded before extracting them.
Replace `vX.Y.Z` and the example archive name with your tag and download.

```sh
repo=zaubermaerchen/khsier
version=vX.Y.Z
archive="khsier_${version}_linux_amd64.tar.gz"
gh release verify "$version" --repo "$repo" &&
  gh release verify-asset "$version" "$archive" --repo "$repo" &&
  gh release verify-asset "$version" SHA256SUMS --repo "$repo"
```

If verification fails, stop before extracting the archive.

### Verify build provenance

For releases published with build provenance, verify that the archive came
from khsier's release workflow at the expected tag. Use a recent GitHub CLI
and substitute your release tag and archive name.

```sh
repo=zaubermaerchen/khsier
version=vX.Y.Z
archive="khsier_${version}_linux_amd64.tar.gz"
gh attestation verify "$archive" --repo "$repo" \
  --signer-workflow "$repo/.github/workflows/release.yml" \
  --source-ref "refs/tags/$version"
```

If you know the expected commit, add `--source-digest` followed by its full
commit SHA. Releases through v0.9.0 have no build provenance.

### Check the SHA-256 checksum

This check also works for v0.9.0 and earlier releases, which predate immutability.
Verify the downloaded archive against the accompanying `SHA256SUMS` before extracting it.
Replace `vX.Y.Z` with your release tag:

```sh
version=vX.Y.Z
archive="khsier_${version}_linux_amd64.tar.gz"
grep -F -- "  $archive" SHA256SUMS > "$archive.sha256" || exit 1
sha256sum -c "$archive.sha256"
```

On macOS, use `shasum -a 256 -c "$archive.sha256"` with the macOS archive name.
On Windows PowerShell:

```powershell
$version = "vX.Y.Z"
$archive = "khsier_${version}_windows_amd64.zip"
$expected = (Get-Content SHA256SUMS | Where-Object { $_ -like "*  $archive" }).Split()[0]
$actual = (Get-FileHash -Algorithm SHA256 $archive).Hash.ToLowerInvariant()
if ($actual -ne $expected) { throw "checksum mismatch: $archive" }
```

## Example

```sh
producer | khsier --idle 250ms 2>events.jsonl | consumer
```

The consumer receives the original bytes, while `events.jsonl` records stream boundaries
and idle/resume transitions. See the [specification](docs/SPEC.md) (in Japanese) for precise semantics.

## Usage

```text
khsier [--idle DURATION] [--events-fd N]
khsier --help
khsier --version
khsier --describe
```

`--idle` is optional and accepts a positive Go duration such as `250ms` or
`2s`. Both `--idle DURATION` and `--idle=DURATION` are supported. Without the
option, khsier emits only `bos` and `eos`. With it, khsier can additionally
emit `idle` and `resume`.

`--events-fd N` and `--events-fd=N` select a writable decimal file descriptor
of at least 3; duplicate specification is rejected. Writable descriptors are
accepted, including regular files and pipes. The descriptor is borrowed:
khsier duplicates it internally and closes only that duplicate. It sets
`FD_CLOEXEC` on the duplicate and, once the descriptor is accepted, on the
descriptor number you passed, so that neither is inherited by a program started
by the same process; a rejected descriptor is left untouched. The open file
description and its status flags (such as `O_NONBLOCK`) are never changed.
Writes remain synchronous;
blocking descriptors are recommended. A nonblocking descriptor is accepted, but if it is not ready for a
write, `EAGAIN` (or `EWOULDBLOCK`) is an event-output failure: khsier disables
later events, continues forwarding data, and returns status 1 without a runtime
diagnostic. Interrupted writes (`EINTR`) also fail without retry. khsier does
not wait for a nonblocking descriptor to become writable or change its flags.

Dedicated event output is supported on AIX, Android, macOS (Darwin),
DragonFly BSD, FreeBSD, illumos, iOS, Linux, NetBSD, OpenBSD, and Solaris.
Windows and other unsupported systems retain default output behavior but
reject an explicit `--events-fd` before reading stdin.

```sh
producer | khsier --events-fd 3 3>events.jsonl | consumer
```

The selected descriptor receives only lifecycle JSONL. Human-readable startup
diagnostics always go to stderr. Without `--events-fd`, stderr receives both
lifecycle events and possible startup diagnostics, so it is not unconditionally
JSONL. Invalid arguments or an unusable descriptor fail before reading stdin,
with status 2 and a stderr diagnostic; events never fall back to stderr.

Without `--events-fd`, stderr is a machine interface that carries the lifecycle
events, with these caveats:

- Before a successful start, stderr receives only a diagnostic and no events.
  After a successful start, khsier writes only events to stderr and no
  diagnostics while the stream is processed.
- Events are written with the `backpressure` profile. A slow or stalled stderr
  reader slows or stops the data passthrough too.
- A partial write can leave the last record incomplete, so readers must
  discard a final line that does not end in a newline.
- Output from a fatal Go runtime error (a panic, for example) is outside this
  guarantee, because khsier does not control it.

A pre-start diagnostic is written in a single write, and khsier waits for it for
at most 200 ms. A closed or stalled stderr therefore cannot keep khsier from
exiting with status 2, but the diagnostic can be lost in that case.

Every event is one JSON object with exactly these fields:

```json
{"event":"bos","timestamp":"2026-09-21T00:00:00.123456789Z"}
```

Event output follows the `backpressure` profile of the shared interface
specification (O2). Events are written synchronously, so while an event write is
blocked, no new stdin read starts and no data is forwarded until the write
completes. If an event write fails (for example EPIPE or a partial write),
khsier writes no later events and data keeps flowing; the exit status is 1 even
after EOF or a downstream disconnect, and on an endless stream the failure is
visible only from the final exit status. A partial write can leave the last line incomplete; readers must discard
a final line that does not end in a newline.

Timestamps are UTC RFC3339Nano values. A
`bos` or `resume` record is written immediately after the corresponding data is
observed by stdin and before those same bytes are written to stdout.

## Lifecycle

`bos` is emitted for the first non-empty stdin read. In idle mode, `idle` is
emitted once when the observer has already seen data and is waiting for its
next stdin read for the configured duration. `resume` is emitted when data is
subsequently observed after that idle transition. `eos` is emitted only after
stdin returns `io.EOF` and any data returned with that EOF has been copied
successfully.

The idle definition is intentionally about readiness to wait for the next
read, not elapsed wall-clock time since the last data observation. In
particular, stdout backpressure stops the idle timer: khsier does not start the
next read until the preceding stdout write completes, and it performs no
read-ahead or additional buffering. A zero-byte, nil-error read is not fresh
activity: it keeps the same idle observation window while khsier proceeds with
the single next read. An initially empty stream therefore emits `eos` without
a preceding `bos`.

Signals and stdout write failures do not produce `eos`, because neither means
that stdin EOF was observed. SIGINT, SIGTERM, and similar signals retain their
normal process-termination behavior. On Unix, khsier subscribes to SIGPIPE
first thing in `main` so that a broken pipe on stdout or stderr surfaces as
EPIPE and a downstream disconnect is treated as a successful early
termination; other stdout failures return status 1. If an event write
fails, subsequent event writes are disabled, passthrough continues, and the
final status is 1, even if stdout subsequently fails with EPIPE. Event writes
are not retried and the destination does not change. No runtime diagnostic is
appended to either the event stream or stderr. A failed event write can leave
an incomplete final JSONL record.

Failure to close the internal event descriptor duplicate also returns status 1,
without a diagnostic. EOS means input EOF was observed and its accompanying
data was successfully forwarded; it does not guarantee event-output durability.
A subsequent close failure does not retract an already delivered EOS. khsier
does not call fsync.

## Exit status

The following table applies to stream mode. See the description section below
for `--describe` exit statuses.

| Condition | Status |
| --- | ---: |
| stdin EOF and all writes succeed | 0 |
| downstream broken pipe, with no event-output failure | 0 |
| input failure or stdout failure other than broken pipe | 1 |
| event write or internal event descriptor close failure | 1 |
| invalid arguments, unusable event FD, or `--events-fd` on an unsupported OS (before stdin is read) | 2 |

`--help`, `--version`, and `--describe` return 0 on success and also when stdout
is a closed pipe (a downstream disconnect, judged the same way as in stream
mode, Windows included). Any other write error prints a diagnostic and returns
1. `-h` and `--help` take precedence over every other argument, wherever they
appear, and return 0.

Pre-start errors write a diagnostic to stderr, never read stdin, and write
nothing to stdout. Status 1 for them (khsier before v0.9.0) is now 2.

## Machine-readable description

```sh
khsier --describe
```

This standalone mode writes one JSON object followed by a newline to stdout,
describing the binary's static public contract and capabilities. It never
reads stdin, forwards data, emits lifecycle events, or prepares an event FD.
The exception is `-h` and `--help`, which take precedence and exit 0; all other
arguments, including a second `--describe`, are rejected.

The description includes options, event prerequisites, lifecycle record
formats, ordering/backpressure semantics, output behavior, EOS limits, and
exit statuses. `--events-fd` is listed on every platform; its `supported` value
lets consumers check the binary's capability directly. FD metadata specifies
a minimum of 3 without advertising a maximum; startup validation still applies.

`schema_version` is 2 and is independent of the tool version. The description
has top-level `name` and `version` fields (`khsier` and the same value as
`--version`); v0.8.0's `tool` object (`schema_version` 1) is gone. The top-level
`capabilities` object lists what this build can do: `{"events_fd":
{"profile": "backpressure"}}` where `--events-fd` is supported, and `{}`
elsewhere. `event_output.profile` is `backpressure`. In `options`, `--help`
has `priority: "highest"` and is not `standalone`, because `--help` takes
precedence over every other argument; `--version` and `--describe` remain
`standalone`. Consumers ignore unknown fields and identify options and
events by name. Ordering, whitespace, and exact explanatory wording are not
contractual. See the [specification](docs/SPEC.md) (in Japanese), section 8, for field definitions and compatibility rules.

Complete output returns status 0, as does a downstream disconnect (EPIPE).
Invalid arguments return status 2. Other stdout failures, including short
writes, produce a stderr diagnostic and status 1.
A failed output may leave incomplete JSON on stdout.

## Go library

The module root exports `Observe` for observing an `io.Reader` while copying to
an `io.Writer`:

```go
err := khsier.Observe(in, out, khsier.Options{Idle: 250 * time.Millisecond}, func(event khsier.Event) {
    switch event.Kind {
    case khsier.EventBOS, khsier.EventIdle, khsier.EventResume, khsier.EventEOS:
        // React to the observed stream boundary.
    }
})
```

Import `github.com/zaubermaerchen/khsier` and `time`. `Event` contains `Kind`
(`EventKind`) and `Timestamp` (`time.Time`). The callback runs synchronously;
`nil` ignores events. `Options{}` disables idle monitoring while retaining
BOS/EOS. A negative `Idle` fails before any copying or event notification.
`Observe` never closes either stream and returns read/write errors, including
broken pipes and short writes. The CLI retains its own JSONL and exit-status
handling. See the [specification](docs/SPEC.md) (in Japanese), section 11, for details.

## Related pipeline tools

`khsier` is one of the [pipeline tools](https://github.com/zaubermaerchen/docs/blob/main/pipeline-tools/README.md),
small composable tools that make the flow of a Unix pipeline observable and
controllable. The list of tools and their roles is kept there.

## Development

```sh
go test ./...
go test -race ./...
go vet ./...
```

The implementation and existing tests were extracted from
[pipewisp](https://github.com/zaubermaerchen/pipewisp/tree/c7fe99dc856c8b2d7703d87f321501b175d6c1e8).
