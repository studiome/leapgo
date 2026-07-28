// Command genrecordings regenerates the JSON recordings embedded in the mock
// package.
//
// Run it after changing anything in mock/factory.go:
//
//	go generate ./mock/...
//
// TestBundledRecordingsAreCurrent fails if the files on disk have drifted from
// what the factory now produces.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/studiome/leapgo/mock"
)

func main() {
	dir := flag.String("dir", "mock/recordings", "directory to write the recordings into")
	duration := flag.Duration("duration", time.Second, "length of each recording")
	rate := flag.Float64("rate", mock.DefaultFrameRate, "frame rate to generate at")
	flag.Parse()

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, scenario := range mock.Scenarios() {
		rec := mock.Generate(scenario, *duration, float32(*rate))
		path := filepath.Join(*dir, string(scenario)+".json")
		if err := rec.WriteFile(path); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s: %d frames\n", path, len(rec.Frames))
	}
}
