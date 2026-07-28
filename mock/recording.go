package mock

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/studiome/leapgo"
)

//go:embed recordings/*.json
var recordings embed.FS

// Recording is a captured or generated sequence of frames.
//
// Recordings are plain JSON, in the same format LeapSwift writes, so a file
// produced by either binding loads in the other. One file per scenario ships
// with this package; [Generate] builds them, and you can also [Write] your own
// and [Load] it back.
type Recording struct {
	// Name is the scenario the recording was generated from, or any label for
	// a hand-authored one.
	Name string `json:"name"`
	// Rate is the frame rate the recording was captured at, in hertz.
	Rate float32 `json:"frameRate"`
	// Frames are the recorded frames, in order.
	Frames []leapgo.Frame `json:"frames"`
}

// DefaultFrameRate is the rate a [Server] streams at, and the rate the bundled
// recordings were generated at.
const DefaultFrameRate = 30

// Generate builds a recording of scenario, procedurally.
//
// This is exactly how the bundled JSON files are produced; see the generator in
// internal/genrecordings.
func Generate(scenario Scenario, duration time.Duration, rate float32) Recording {
	if rate <= 0 {
		rate = DefaultFrameRate
	}
	count := int(duration.Seconds()*float64(rate) + 0.5)
	frames := make([]leapgo.Frame, count)
	for i := range frames {
		elapsed := time.Duration(float64(i) / float64(rate) * float64(time.Second))
		frames[i] = NewFrame(scenario, int64(i), elapsed, rate)
	}
	return Recording{Name: string(scenario), Rate: rate, Frames: frames}
}

// Bundled returns the recording that ships with this package for scenario.
func Bundled(scenario Scenario) (Recording, error) {
	data, err := recordings.ReadFile("recordings/" + string(scenario) + ".json")
	if err != nil {
		return Recording{}, fmt.Errorf("mock: no bundled recording for scenario %q: %w", scenario, err)
	}
	return decode(data)
}

// Load reads a recording from a JSON file.
func Load(name string) (Recording, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return Recording{}, fmt.Errorf("mock: reading recording: %w", err)
	}
	rec, err := decode(data)
	if err != nil {
		return Recording{}, fmt.Errorf("mock: %s: %w", name, err)
	}
	return rec, nil
}

// LoadFS reads a recording from name in fsys, for recordings embedded in a
// program or served from anywhere other than the filesystem.
func LoadFS(fsys fs.FS, name string) (Recording, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Recording{}, fmt.Errorf("mock: reading recording: %w", err)
	}
	rec, err := decode(data)
	if err != nil {
		return Recording{}, fmt.Errorf("mock: %s: %w", name, err)
	}
	return rec, nil
}

func decode(data []byte) (Recording, error) {
	var rec Recording
	if err := json.Unmarshal(data, &rec); err != nil {
		return Recording{}, fmt.Errorf("decoding recording: %w", err)
	}
	return rec, nil
}

// Write encodes the recording as JSON to w.
//
// Keys are emitted in Go's struct order, which is stable across runs, so a file
// written twice is byte-for-byte identical and diffs cleanly.
func (r Recording) Write(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "")
	if err := enc.Encode(r); err != nil {
		return fmt.Errorf("mock: encoding recording: %w", err)
	}
	return nil
}

// WriteFile encodes the recording as JSON to name, replacing any existing file.
func (r Recording) WriteFile(name string) error {
	f, err := os.Create(name)
	if err != nil {
		return fmt.Errorf("mock: writing recording: %w", err)
	}
	if err := r.Write(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("mock: writing recording: %w", err)
	}
	return nil
}

// Duration returns how long the recording plays for at its own frame rate.
func (r Recording) Duration() time.Duration {
	if r.Rate <= 0 {
		return 0
	}
	return time.Duration(float64(len(r.Frames)) / float64(r.Rate) * float64(time.Second))
}
