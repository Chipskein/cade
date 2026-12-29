package retrievalsuite

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"strings"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest/filesource"
)

// Transcripts is what the speech model wrote for the audios of testdata/audio,
// by file name. They are kept in the repository, so the suites do not need the
// model; TestShippedTranscriptsWithModel checks them against it.
type Transcripts map[string]Transcript

// Transcript is one audio, as the model heard it.
type Transcript struct {
	Model    string           `json:"model"`
	Revision int              `json:"revision"`
	Parts    []TranscriptPart `json:"parts"`
}

// TranscriptPart is what was said from StartMS on.
type TranscriptPart struct {
	StartMS int64  `json:"start_ms"`
	Text    string `json:"text"`
}

// LoadTranscripts reads testdata/queries/transcripts.json.
//
//	transcripts, err := retrievalsuite.LoadTranscripts(file)
func LoadTranscripts(reader io.Reader) (Transcripts, error) {
	var transcripts Transcripts
	if err := json.NewDecoder(reader).Decode(&transcripts); err != nil {
		return nil, fmt.Errorf("decode transcripts, expected {file: {model, revision, parts}}: %w", err)
	}
	return transcripts, nil
}

// audio is t as ingestion would leave it in the file's event.
func (t Transcript) audio() event.Audio {
	audio := event.Audio{Status: event.AudioTranscribed, Model: t.Model, Revision: t.Revision}
	texts := make([]string, len(t.Parts))
	for index, part := range t.Parts {
		texts[index] = part.Text
		audio.PartStarts = append(audio.PartStarts, time.Duration(part.StartMS)*time.Millisecond)
	}
	audio.Transcript = strings.Join(texts, event.TranscriptSeparator)
	return audio
}

// FillAudios gives the events naming an audio fixture its transcript, as the
// file collector does (#59).
//
//	err := corpus.FillAudios(transcripts)
func (c *Corpus) FillAudios(transcripts Transcripts) error {
	for i := range c.Events {
		corpusEvent := &c.Events[i]
		if corpusEvent.Audio == "" {
			continue
		}
		path := (event.Event{Metadata: corpusEvent.Metadata}).File().Path
		transcript, known := transcripts[corpusEvent.Audio]
		if corpusEvent.Source != event.SourceFile || path == "" || !known {
			return fmt.Errorf("corpus event %q: audio %q on a %s event at %q, expected a file event with metadata.path and a stored transcript",
				corpusEvent.ID, corpusEvent.Audio, corpusEvent.Source, path)
		}
		audio := transcript.audio()
		metadata := maps.Clone(corpusEvent.Metadata)
		maps.Copy(metadata, audio.Metadata())
		corpusEvent.Content, corpusEvent.Metadata = filesource.EventContent(path, audio.SearchableText()), metadata
	}
	return nil
}
