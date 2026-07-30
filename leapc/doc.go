// Package leapc tracks hands with a real Ultraleap device, through the LeapC
// library.
//
// [Open] returns a [Conn], which implements [github.com/studiome/leapgo.Tracker]:
//
//	conn, err := leapc.Open(ctx)
//	if err != nil {
//		return err
//	}
//	defer conn.Close()
//
//	for frame := range conn.Frames() {
//		if hand, ok := frame.Right(); ok {
//			fmt.Println(hand.Palm.Position, hand.PinchStrength)
//		}
//	}
//
// # Requirements
//
// This package uses cgo and links Ultraleap's proprietary LeapC library, so it
// only builds on macOS or Linux with the SDK installed. It needs:
//
//   - Ultraleap Hyperion 6.0 or later, with the tracking service running.
//     Version 6 is a hard requirement, not a recommendation: this package links
//     the version 6 library by name, and Gemini v5 ships version 5 under a
//     different install name, so the build does not link against it.
//   - A Leap Motion Controller 2, the device Hyperion supports.
//
// The header and library are referenced in place from the installation, at the
// location each platform's installer uses:
//
//	macOS   /Applications/Ultraleap Hand Tracking.app/Contents/LeapSDK
//	        {include/LeapC.h, lib/libLeapC.6.dylib}
//	Linux   /usr/include/LeapC.h
//	        /usr/lib/ultraleap-hand-tracking-service/libLeapC.so.6
//
// For an SDK somewhere else, point cgo at it through the environment, which
// takes precedence over the paths compiled in here:
//
//	# macOS
//	export SDK="/opt/LeapSDK"
//	export CGO_CFLAGS="-I$SDK/include"
//	export CGO_LDFLAGS="-L$SDK/lib -lLeapC.6 -Wl,-rpath,$SDK/lib"
//
//	# Linux
//	export SDK="/opt/LeapSDK"
//	export CGO_CFLAGS="-I$SDK/include"
//	export CGO_LDFLAGS="-L$SDK/lib -l:libLeapC.so.6 -Wl,-rpath,$SDK/lib"
//
// A binary built this way resolves the library at run time through the runpath,
// so nothing is copied and nothing is redistributed.
//
// Programs that need to build and test without any of this should depend on
// [github.com/studiome/leapgo] and [github.com/studiome/leapgo/mock], which are
// pure Go, and reach for this package only where a real device is required.
//
// # Connecting is not connected
//
// Open returning nil means the connection was opened locally. It does not mean
// the service answered. Watch [github.com/studiome/leapgo.Tracker.Status] for a
// status with Connected set before concluding that tracking works.
//
// The distinction matters most inside a sandboxed macOS application bundle,
// where LeapC reaches the service over a local socket and so needs the network
// client entitlement:
//
//	<key>com.apple.security.app-sandbox</key><true/>
//	<key>com.apple.security.network.client</key><true/>
//
// Without it the failure is silent: Open succeeds, no error is ever reported,
// and no connected status arrives. A plain command-line program is unaffected.
//
// # Mocking
//
// [MockAuto] falls back to synthetic hands when no device is available and
// switches back the moment a real one starts producing frames, so the same
// binary runs at a desk with a device and on a laptop without one. It is off
// unless asked for, either with [WithMock] or through the [MockEnv]
// environment variable, so a release build cannot start streaming synthetic
// frames on its own.
//
// # Implementation note: why the C shim
//
// LeapC.h is #pragma pack(1) throughout, and cgo lays Go structs out with
// natural alignment. Several LeapC structs consequently have different sizes on
// the two sides — LEAP_HAND is 1084 bytes in C and 1088 in Go — and several
// more are unreachable from Go at all, because they contain anonymous unions
// that cgo renders as opaque byte arrays. Reading them from Go would silently
// take fields from the wrong offsets.
//
// Every LeapC struct is therefore handled in C, in shim.c, which copies what is
// needed into plain structs that both languages lay out identically.
// TestShimLayoutMatches checks that they still do.
package leapc
