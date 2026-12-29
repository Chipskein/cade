package event

import (
	"maps"
	"strconv"
	"strings"
	"time"
)

// AudioStatus is where a file event's audio stands in being transcribed (#59).
type AudioStatus string

const (
	// AudioNone: not an audio, or audio is off.
	AudioNone AudioStatus = ""
	// AudioTranscribed: the event's text holds what was said, if anything.
	AudioTranscribed AudioStatus = "transcribed"
	// AudioPending: waits for a later `ingest` (the per-run limit).
	AudioPending AudioStatus = "pending"
	// AudioUnreadable: did not decode or is above a limit; tried again only
	// when the file changes.
	AudioUnreadable AudioStatus = "unreadable"
)

// Audio is the audio part of a file event's metadata. The transcript, with the
// model and revision that wrote it, is kept by the store as a representation
// of the Audio entity, not in the event (WithoutTranscript). SHA256 identifies
// the audio across moves and copies and keys the entity.
type Audio struct {
	SHA256   string
	Status   AudioStatus
	Duration time.Duration
	// PartStarts is when each part of the transcript starts, one for each
	// part Transcript is divided in.
	PartStarts []time.Duration
	Model      string
	Revision   int
	// Transcript holds the parts, divided by TranscriptSeparator.
	Transcript string
}

// TranscriptSeparator divides the parts of a transcript. It is the page
// separator of package chunking (which cannot be imported here), so a chunk
// belongs to one part as it does to one page of a PDF.
const TranscriptSeparator = "\f"

// Audio metadata keys, as stored. AudioTranscriptKey is prose, which the masks
// of package privacy must not read as an address.
const (
	keyAudioSHA256     = "audio_sha256"
	AudioStatusKey     = "audio_status"
	keyAudioDuration   = "audio_duration_ms"
	keyAudioPartStarts = "audio_part_starts_ms"
	keyAudioModel      = "audio_model"
	keyAudioRevision   = "audio_revision"
	AudioTranscriptKey = "audio_transcript"

	partStartSeparator = ";"
)

// Metadata is the stored form of a, merged into a file's metadata.
func (a Audio) Metadata() Metadata {
	starts := make([]string, len(a.PartStarts))
	for index, start := range a.PartStarts {
		starts[index] = milliseconds(start)
	}
	return Metadata{keyAudioSHA256: a.SHA256, AudioStatusKey: string(a.Status), keyAudioDuration: milliseconds(a.Duration),
		keyAudioPartStarts: strings.Join(starts, partStartSeparator), keyAudioModel: a.Model, keyAudioRevision: strconv.Itoa(a.Revision),
		AudioTranscriptKey: a.Transcript}
}

func milliseconds(length time.Duration) string {
	return strconv.FormatInt(length.Milliseconds(), 10)
}

// Audio reads e's metadata as an audio; Status is AudioNone for a file that is
// not one. A stored event has no transcript.
func (e Event) Audio() Audio {
	m := e.Metadata
	revision, _ := strconv.Atoi(m[keyAudioRevision])
	return Audio{SHA256: m[keyAudioSHA256], Status: AudioStatus(m[AudioStatusKey]), Duration: parseMilliseconds(m[keyAudioDuration]),
		PartStarts: parsePartStarts(m[keyAudioPartStarts]), Model: m[keyAudioModel], Revision: revision, Transcript: m[AudioTranscriptKey]}
}

func parseMilliseconds(encoded string) time.Duration {
	value, _ := strconv.ParseInt(encoded, 10, 64)
	return time.Duration(value) * time.Millisecond
}

func parsePartStarts(encoded string) []time.Duration {
	if encoded == "" {
		return nil
	}
	var starts []time.Duration
	for start := range strings.SplitSeq(encoded, partStartSeparator) {
		starts = append(starts, parseMilliseconds(start))
	}
	return starts
}

// audioTextLabel opens a transcript in its event's text, in Portuguese like
// the label of an image.
const audioTextLabel = "Áudio: "

// SearchableText is what a transcribed audio adds to its event's text; "" for
// one where nobody speaks.
//
//	content := "reuniao.m4a\n" + audio.SearchableText()
func (a Audio) SearchableText() string {
	if a.Status != AudioTranscribed || strings.Trim(a.Transcript, TranscriptSeparator) == "" {
		return ""
	}
	return audioTextLabel + a.Transcript
}

// WithoutTranscript is e as the store keeps it: the transcript, its model and
// revision live in a representation. The text keeps it, for the search.
//
//	stored := ev.WithoutTranscript() // stored.Audio().Transcript == ""
func (e Event) WithoutTranscript() Event {
	metadata := maps.Clone(e.Metadata)
	for _, key := range []string{keyAudioModel, keyAudioRevision, AudioTranscriptKey} {
		delete(metadata, key)
	}
	e.Metadata = metadata
	return e
}
