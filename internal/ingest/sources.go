package ingest

import (
	"fmt"

	"github.com/chipskein/cade/internal/event"
)

// SourceSpec registers one kind of source with the CLI. Adding a source
// (e.g. Teams, RF1.4) means appending a SourceSpec; nothing else changes.
type SourceSpec struct {
	// Name is what the user types: `cade ingest <Name> [target...]`.
	Name string
	// DefaultTargets are used when no target is given on the command line.
	DefaultTargets []string
	NewCollector   func(target string) (EventCollector, error)
}

// FindSource returns the spec named name.
func FindSource(specs []SourceSpec, name string) (SourceSpec, error) {
	for _, spec := range specs {
		if spec.Name == name {
			return spec, nil
		}
	}
	return SourceSpec{}, fmt.Errorf("unknown source %q, expected one of %v", name, SourceNames(specs))
}

// SourceNames lists the registered source names in order.
func SourceNames(specs []SourceSpec) []string {
	names := make([]string, len(specs))
	for i, spec := range specs {
		names[i] = spec.Name
	}
	return names
}

// ImageCaptions maps a file's absolute path to its image metadata, decided
// before the embedder loads (phase 19); a file absent from it is ingested
// as before.
type ImageCaptions map[string]event.Image

// PDFReading is what was read from a PDF: Text holds its pages, divided by
// chunking.PageSeparator, and PageImages the scanned pages described.
type PDFReading struct {
	PDF        event.PDF
	Text       string
	PageImages []event.PDFPageImage
}

// PDFReadings maps a file's absolute path to what was read from it, decided
// before the embedder loads (#108); a file absent from it is ingested as
// before, by its name.
type PDFReadings map[string]PDFReading

// AudioReadings maps a file's absolute path to its audio metadata and
// transcript (#59); a file absent from it is ingested by its name.
type AudioReadings map[string]event.Audio

// VideoReading is what was read from a video: its pictures in Video, its sound
// in Speech, and Text with both in the order of the video.
type VideoReading struct {
	Video  event.Video
	Speech event.Audio
	Text   string
}

// VideoReadings maps a file's absolute path to what was read from it (#60); a
// file absent from it is ingested by its name.
type VideoReadings map[string]VideoReading

// FileReadings is what the first stages of `ingest` learned from the files the
// models read, for the collectors, which have neither the models nor the
// store. Its maps are filled after the collectors' specs are made.
type FileReadings struct {
	Captions ImageCaptions
	PDFs     PDFReadings
	Audios   AudioReadings
	Videos   VideoReadings
}

// NewFileReadings has every map ready to be filled.
//
//	readings := ingest.NewFileReadings()
func NewFileReadings() FileReadings {
	return FileReadings{Captions: ImageCaptions{}, PDFs: PDFReadings{}, Audios: AudioReadings{}, Videos: VideoReadings{}}
}
