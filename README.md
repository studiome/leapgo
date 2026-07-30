# leapgo

A Go binding for Ultraleap hand tracking on macOS and Linux, wrapping the
`LeapC` API in channels, contexts, and plain structs.

Hand tracking itself is provided by **Ultraleap Hand Tracking** and Ultraleap
hardware. leapgo performs no tracking of its own — it is a thin Go binding over
Ultraleap's tracking service.

```go
conn, err := leapc.Open(ctx)
if err != nil {
    return err
}
defer conn.Close()

for frame := range conn.Frames() {
    if hand, ok := frame.Right(); ok {
        fmt.Println(hand.Palm.Position, hand.PinchStrength)
    }
}
```

This is a Go port of [LeapSwift](https://github.com/studiome/LeapSwift). It
reads LeapSwift's mock recordings directly — see
[Recordings](#recordings) for the one field that differs going the other way.

## Features

- Channel-based delivery — `for frame := range conn.Frames()`, no callbacks
- Lossy by design: a slow consumer drops frames instead of stalling the poll
  loop, with a count of what it missed
- `context.Context` for cancellation, `errors.Is` for conditions
- Plain copied structs — a frame stays valid for as long as you hold it
- Synthetic hand tracking that needs no device, in a pure-Go package that
  builds and tests on any machine

## Package layout

| Package | cgo | What it is |
| ------- | --- | ---------- |
| `leapgo` | no | Value types, errors, and the `Tracker` interface |
| `leapgo/mock` | no | Synthetic hand tracking: scenarios and recordings |
| `leapgo/leapc` | **yes** | The real device, through `libLeapC` |

Only `leapgo/leapc` needs the Ultraleap SDK. Code that depends on the first two
builds, tests, and runs anywhere — including CI runners with no Ultraleap
installation — which is what makes the tracking-independent parts of a project
testable off the desk it was written at.

## Requirements

- macOS or Linux, and Go 1.24 or later
- **Ultraleap Hyperion 6.0 or later**, with the tracking service running.
  [Download](https://www.ultraleap.com/downloads/leap-motion-controller-2/)
- A **Leap Motion Controller 2**, the device Hyperion supports

> Version 6 is a hard requirement, not a recommendation. leapgo links the
> version 6 library by name — `libLeapC.6.dylib` on macOS, `libLeapC.so.6` on
> Linux. The previous release, **Ultraleap Gemini** (v5), ships version 5 under
> a different install name, so the build will not link against it. Hyperion also
> does not support the original Leap Motion Controller, for which Gemini v5
> remains current.

Nothing above is needed to use `leapgo` and `leapgo/mock` alone.

## Installation

```bash
go get github.com/studiome/leapgo
```

**This repository does not bundle `libLeapC`.** The Ultraleap library and
headers are proprietary and cannot be redistributed, so the build references
them in place from your local installation:

| Platform | What | Where the build looks |
| -------- | ---- | --------------------- |
| macOS | `LeapC.h` | `/Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK/include` |
| macOS | `libLeapC.6.dylib` | `/Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK/lib` |
| Linux | `LeapC.h` | `/usr/include`, where the service package installs it |
| Linux | `libLeapC.so.6` | `/usr/lib/ultraleap-hand-tracking-service` |

On Linux those are the paths the `ultraleap-hand-tracking-service` package uses,
so a stock install needs nothing further. For an SDK somewhere else, point cgo at
it through the environment. These take precedence over the paths compiled into
the package:

```bash
# macOS
export SDK="/opt/LeapSDK"
export CGO_CFLAGS="-I$SDK/include"
export CGO_LDFLAGS="-L$SDK/lib -lLeapC.6 -Wl,-rpath,$SDK/lib"

# Linux
export SDK="/opt/LeapSDK"
export CGO_CFLAGS="-I$SDK/include"
export CGO_LDFLAGS="-L$SDK/lib -l:libLeapC.so.6 -Wl,-rpath,$SDK/lib"
```

A binary built this way resolves the library at run time through the runpath, so
nothing is copied and nothing is redistributed.

## Trying it

`cmd/leapdump` prints tracking to the terminal and doubles as an installation
check:

```bash
go run ./cmd/leapdump
```

```
tracking service 6.2.0
status: connected
status: connected, device LE510000200000DBDF-6710-0000000000
frame 962     119.1 Hz
  right palm (   12.4   187.0    31.9) mm  pinch 0.08  grab 0.12  extended TIMRP
```

With no device, or none installed at all:

```bash
go run ./cmd/leapdump -mock always -scenario pinch
```

## Consuming frames

A `Tracker` exposes three channels. Frames drive the work, status says whether
to trust them, and errors carry the failures that have nowhere to be returned —
the ones that happen while the tracker is processing an event rather than
inside a call you made.

```go
for {
    select {
    case frame, ok := <-conn.Frames():
        if !ok {
            return nil // tracker closed
        }
        render(frame)

    case status := <-conn.Status():
        log.Println(status)

    case err := <-conn.Errors():
        log.Println("tracking problem:", err)
    }
}
```

All three close when the tracker stops, whether from `Close` or from
cancellation of the context it was opened with.

### Dropped frames, not stalled tracking

`Frames()` is buffered and lossy. A Leap Motion Controller 2 delivers about 120
frames a second, and a consumer that falls behind must not be able to stall the
poll loop, so once the buffer is full the newest frame is discarded rather than
queued. `Dropped()` counts them; `WithBuffer` sizes the slack.

Errors drop the same way. Status does the opposite and discards the *oldest*,
because status is level-triggered: the newest value is the current state and
losing it would leave a consumer believing something stale.

### Errors

Conditions are sentinels, matched with `errors.Is`. A raw result code from the
C library matches the corresponding sentinel too, so callers never need to know
the numbers:

```go
if errors.Is(err, leapgo.ErrNoDevice) {
    // ...
}
```

`*leapgo.ResultError` carries the failing LeapC call and its `eLeapRS` for the
cases where you do want them.

## Mock mode

Hand tracking normally needs the Ultraleap service and a physical device.
`leapgo/mock` streams synthetic hands instead, so UI and gesture logic can be
built, demonstrated, and tested without either.

```go
tracker := mock.Start(ctx, mock.WithScenario(mock.Pinch))
defer tracker.Close()

for frame := range tracker.Frames() {
    // Exactly the same frames a real device would deliver.
}
```

`leapc` can also fall back to it. **Mocking is off unless asked for**: a plain
`leapc.Open(ctx)` talks to real LeapC, so a release build cannot start streaming
synthetic frames on its own.

| Policy | Behaviour |
| ------ | --------- |
| `MockOff` | Real device only. The default. |
| `MockAuto` | Try the real device; fall back if the connection fails, no device is attached, or an attached device produces no frames. Switches back the moment real frames arrive. |
| `MockAlways` | Synthetic only. LeapC is never called. |

Set it with `leapc.WithMock(...)`, or leave it to the `LEAPGO_MOCK`
environment variable, which accepts `off`/`disabled`/`0`, `auto`/`whennodevice`,
and `always`/`on`/`1`:

```bash
LEAPGO_MOCK=always go run ./cmd/leapdump
```

Scenarios are `NoHands`, `IdleRightHand`, `BothHandsIdle`, `OpenClose`, `Pinch`,
and `Wave`. Each is periodic, so its recording loops seamlessly.

### Recordings

`mock.Recording` is JSON, in the format LeapSwift uses:

```go
rec, err := mock.Bundled(mock.Wave)   // ships with the package
tracker.Play(rec, true)               // loop it
```

`leapdump -record out.json` captures a live session, and `mock.Load` replays it.

The frames a scenario generates are a pure function of the scenario and the
elapsed time — no clock, no randomness — so a given moment always looks the
same. `go generate ./mock/...` regenerates the bundled files; a test fails if
they have drifted.

**Interoperating with LeapSwift.** leapgo loads LeapSwift's recordings as they
are. Exactly one field stops it working in the other direction: the hand type.
Swift synthesises `Codable` for a payload-free enum as a wrapped object, so
LeapSwift writes

```json
"type": {"right": {}}
```

where leapgo writes `"type": "right"`. Every other key, and the encoding of
vectors, quaternions, and the two microsecond durations, is identical. leapgo
accepts both spellings on the way in; LeapSwift accepts only its own, so
replaying a leapgo recording there needs a custom `HandType` decoder on the
Swift side.

## Notes on the port

Two things about `LeapC.h` shape the whole binding, and are worth knowing if you
are working on it.

**Every LeapC struct is `#pragma pack(1)`.** cgo lays Go structs out with
natural alignment and cannot always reconcile the two — and where it fails, it
fails silently. On macOS/arm64 and Linux/amd64 alike:

| Struct | C | Go |
| ------ | - | -- |
| `LEAP_HAND` | 1084 | 1088 |
| `LEAP_DEVICE_REF` | 12 | 16 |
| `LEAP_DEVICE_INFO` | 44 | 48 |
| `LEAP_CONNECTION_CONFIG` | 20 | 24 |

Reading `LEAP_HAND` from Go would take fields from the wrong offsets, and
handing `LeapGetDeviceList` a Go slice of `LEAP_DEVICE_REF` would stride 16
bytes over a list written at 12.

**Most of them contain anonymous unions**, which cgo renders as opaque byte
arrays. `LEAP_VECTOR` is one of them, so not even `v.x` is reachable from Go.

So no LeapC struct crosses into Go. `leapc/shim.c` does all of it in C and
copies what is needed into flat structs that both languages lay out identically;
`TestShimLayoutMatches` fails if that ever stops being true. The poll and the
copy happen in a single C call, which also makes the lifetime rule structural:
every pointer in a `LEAP_CONNECTION_MESSAGE` dies at the next
`LeapPollConnection`, and there is no window in which Go could hold one.

## Tests

```bash
go test ./...
```

`leapgo` and `leapgo/mock` need nothing installed. `leapgo/leapc` needs the SDK
to compile, and its live tests skip themselves when no service or device is
present, so the suite passes on a machine that has the SDK but nothing plugged
in.

Two tests carry most of the confidence in the port:

- `TestMatchesLeapSwiftRecordings` regenerates all six scenarios and compares
  every joint, quaternion, and derived value against recordings produced by
  LeapSwift's own implementation. Agreement is about one float32 ULP.
- `TestHandFieldMapping` pushes a hand built in C, with a distinct value in
  every field, through the same conversion a polled frame takes. Real tracking
  data is plausible in every field at once, so a mapping that reads
  `stabilized` where it meant `velocity` looks entirely reasonable; distinct
  values make it a hard failure.

## Coordinate system

Positions are in millimetres relative to the device centre. X is positive
toward the user's right, Y positive upward, and Z positive toward the user.

## Licence

leapgo is available under the MIT licence. See [LICENSE](LICENSE), and
[NOTICE](NOTICE) for what that licence does and does not cover.

The MIT licence covers **only the Go source code in this repository**. It does
not cover the Ultraleap Tracking SDK, the Ultraleap Hand Tracking Software, or
`libLeapC`, none of which are redistributed here. Those are proprietary works of
Ultraleap Limited, licensed separately under the Ultraleap Enterprise Licence,
included with your Ultraleap installation at
`/Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK/LICENSE.md` on macOS
and `/usr/share/doc/ultraleap-hand-tracking-service/LICENSE.md` on Linux.

By installing and using the Ultraleap SDK you accept that agreement directly
with Ultraleap. leapgo grants you no rights to it, and using leapgo does not
change your obligations under it. Some points to be aware of, which are yours to
comply with and not exhaustive — read the agreement itself:

- Redistributing `libLeapC` is permitted only as packaged with your own
  application, and never as a standalone file or in a source repository.
- Applications using Ultraleap technology must attribute Ultraleap.
- The agreement prohibits use in certain fields, including weapons, gambling,
  and nuclear energy, and prohibits high-risk uses where failure could cause
  death, injury, or severe property or environmental damage.

## Acknowledgements

Hand tracking technology by [Ultraleap](https://www.ultraleap.com/).
Ultraleap, Leap Motion, and related marks are trademarks of Ultraleap Limited.
This project is not affiliated with or endorsed by Ultraleap.
