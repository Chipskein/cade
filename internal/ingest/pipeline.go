// Package ingest turns source-specific collectors into stored, embedded
// events. A new source only needs an EventCollector (RNF4.1).
package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/chipskein/cade/internal/chunking"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/privacy"
	"github.com/chipskein/cade/internal/storage"
)

// EmitFunc receives each event a collector produces. Returning an error
// stops the collection.
type EmitFunc func(event.Event) error

// EventCollector reads one source target and emits normalized events.
type EventCollector interface {
	CollectEvents(ctx context.Context, emit EmitFunc) error
}

// AuthoredCollector knows which commits are the user's: after a run it
// names the repository and the user's identities, so commits stored before
// them get marked too.
type AuthoredCollector interface {
	EventCollector
	CommitAuthorship() (repository string, identities []string)
}

// SnapshotCollector emits every file currently under SnapshotRoot, so a
// stored file under that root that was not emitted is gone from the source.
type SnapshotCollector interface {
	EventCollector
	SnapshotRoot() string
}

// EventEstimator knows cheaply, before collecting, about how many events
// it will emit, so the progress can show an ETA (issue #41). Collectors
// that can only tell by reading everything do not implement it.
type EventEstimator interface {
	EventCollector
	EstimateEvents(ctx context.Context) (int, error)
}

// Report counts what one ingestion run did.
type Report struct {
	Collected int
	Inserted  int
	// Updated counts stored events whose content changed at the source
	// (an edited Teams message) and were replaced.
	Updated       int
	AlreadyStored int
	// Removed counts files newly found missing from a snapshot's root.
	Removed int
}

// Pipeline embeds and stores collected events, skipping known ones (RF1.5).
type Pipeline struct {
	store          storage.EventStore
	embedder       llm.Embedder
	documentPrefix string
	logger         *slog.Logger
	redact         bool
	emailAliases   bool
	retention      map[event.Source]int
	now            func() time.Time
	eventsPerBatch int
}

// NewPipeline wires a pipeline. documentPrefix is prepended to the text
// before embedding (e.g. "search_document: ").
//
//	pipeline := ingest.NewPipeline(store, embedder, "search_document: ", logger)
func NewPipeline(store storage.EventStore, embedder llm.Embedder, documentPrefix string, logger *slog.Logger) *Pipeline {
	return &Pipeline{store: store, embedder: embedder, documentPrefix: documentPrefix, logger: logger, now: time.Now, redact: true, eventsPerBatch: eventsPerCommit}
}

func (p *Pipeline) WithRedaction(enabled bool) *Pipeline { p.redact = enabled; return p }

// WithClock replaces the clock that dates removed files and ages batches.
func (p *Pipeline) WithClock(now func() time.Time) *Pipeline {
	p.now = now
	return p
}

func (p *Pipeline) WithRetention(retention map[event.Source]int) *Pipeline {
	p.retention = retention
	return p
}

// Run drains the collector. Any failure aborts the run rather than skipping
// the event, because a silently missing event breaks timeline trust
// (RNF3.1); re-running is safe thanks to deduplication, and recovers the
// batch the failure rolled back (whose events report still counts).
// progress, when non-nil, receives the running totals after every event.
func (p *Pipeline) Run(ctx context.Context, collector EventCollector, progress ProgressFunc) (Report, error) {
	report, present, err := p.collect(ctx, collector, progress)
	if err != nil {
		return report, err
	}
	if report.Removed, err = p.markRemoved(ctx, collector, present); err != nil {
		return report, err
	}
	if err := p.markAuthorship(ctx, collector); err != nil {
		return report, err
	}
	if err := p.applyRetention(ctx); err != nil {
		return report, err
	}
	return report, p.store.EraseReplacedWords(ctx)
}

// collect stores the collector's events in batches, returning the file
// paths it saw.
func (p *Pipeline) collect(ctx context.Context, collector EventCollector, progress ProgressFunc) (Report, map[string]bool, error) {
	var report Report
	present := map[string]bool{}
	batches := newEventBatcher(p.store, p.now, p.eventsPerBatch)
	err := p.collectFrom(ctx, collector, func(ev event.Event) error {
		ev = p.aliased(privacy.Event(ev, p.redact))
		report.Collected++
		if ev.Source == event.SourceFile {
			present[ev.File().Path] = true
		}
		err := p.ingestInBatch(ctx, batches, ev, &report)
		if progress != nil {
			progress(report)
		}
		return err
	})
	return report, present, batches.finish(err)
}

func (p *Pipeline) ingestInBatch(ctx context.Context, batches *eventBatcher, ev event.Event, report *Report) error {
	writer, err := batches.writer(ctx)
	if err != nil {
		return err
	}
	if err := p.ingestEvent(ctx, writer, ev, report); err != nil {
		return err
	}
	return batches.eventWritten()
}

// applyRetention forgets the events older than each source's limit.
func (p *Pipeline) applyRetention(ctx context.Context) error {
	for source, days := range p.retention {
		if days <= 0 {
			continue
		}
		if _, err := p.store.DeleteBefore(ctx, source, p.now().AddDate(0, 0, -days)); err != nil {
			return err
		}
	}
	return nil
}

// markAuthorship marks the stored commits of an authored collector as the
// user's or not, and gives them the author aliases the option asks for.
func (p *Pipeline) markAuthorship(ctx context.Context, collector EventCollector) error {
	authored, marks := collector.(AuthoredCollector)
	if !marks {
		return nil
	}
	repository, identities := authored.CommitAuthorship()
	changed, err := p.store.MarkCommitAuthorship(ctx, repository, identities)
	p.logger.Debug("commit authorship", "repository", repository, "identities", len(identities), "changed", changed)
	if err != nil {
		return err
	}
	return p.syncEmailAliases(ctx)
}

// markRemoved flags the files a complete snapshot no longer has; other
// collectors emit only what is new, so absence means nothing for them.
func (p *Pipeline) markRemoved(ctx context.Context, collector EventCollector, present map[string]bool) (int, error) {
	snapshot, complete := collector.(SnapshotCollector)
	if !complete {
		return 0, nil
	}
	return p.store.MarkMissingFiles(ctx, snapshot.SnapshotRoot(), present, p.now())
}

// ProgressFunc observes a run's running totals.
type ProgressFunc func(Report)

func (p *Pipeline) ingestEvent(ctx context.Context, writer storage.EventWriter, ev event.Event, report *Report) error {
	forgotten, err := writer.IsForgotten(ctx, ev.UID)
	if err != nil {
		return err
	}
	if forgotten {
		report.AlreadyStored++
		return nil
	}
	stored, known, err := writer.StoredEvent(ctx, ev.UID)
	if err != nil {
		return err
	}
	if known && !Replaces(ev, stored) {
		report.AlreadyStored++
		return nil
	}
	chunks, err := p.chunksFor(ctx, writer, ev)
	if err != nil {
		return err
	}
	if known {
		return p.update(ctx, writer, ev, chunks, report)
	}
	return p.insert(ctx, writer, ev, chunks, report)
}

// Replaces reports whether incoming should overwrite stored. With a
// revision on both sides, only a newer one does, even with the same text (a
// file saved again moves its date); equal revisions keep the stored event,
// so two Teams caches holding different renderings of one version do not
// alternate on every run, unless a newer schema read it differently.
// Without revisions, a changed text does. Text filled in from the Android
// database is never erased by a reading without text.
func Replaces(incoming, stored event.Event) bool {
	if keepsBackupText(incoming, stored) {
		return false
	}
	incomingRevision, hasIncoming := incoming.Revision()
	storedRevision, hasStored := stored.Revision()
	if hasIncoming && hasStored {
		return incomingRevision > storedRevision || (incomingRevision == storedRevision && (readingAdvances(incoming, stored) || schemaAdvances(incoming, stored)))
	}
	return incoming.Content != stored.Content
}

// readingAdvances reports an unchanged file that the models read further. A
// video has a sound too, but must not lose its pictures to gain it.
func readingAdvances(incoming, stored event.Event) bool {
	if incoming.Video().Status != event.VideoNone {
		return videoAdvances(incoming, stored)
	}
	return captionAdvances(incoming, stored) || pdfAdvances(incoming, stored) || audioAdvances(incoming, stored)
}

// schemaAdvances reports the same message read again by a newer revision
// of the schema that stored it, with a different result: the schema was
// regenerated or edited to read it better. A message whose record already
// left the application's cache keeps what the older schema read.
func schemaAdvances(incoming, stored event.Event) bool {
	incomingSchema, incomingRevision, hasIncoming := incoming.SchemaRevision()
	storedSchema, storedRevision, hasStored := stored.SchemaRevision()
	return hasIncoming && hasStored && incomingSchema == storedSchema && incomingRevision > storedRevision && incoming.Content != stored.Content
}

// captionAdvances reports an unchanged image that has just been dealt with:
// described, or found unreadable, after waiting for the per-run limit or
// after images were turned on (phase 19).
func captionAdvances(incoming, stored event.Event) bool {
	storedStatus := stored.Image().Status
	incomingStatus := incoming.Image().Status
	waiting := storedStatus == event.CaptionNone || storedStatus == event.CaptionPending
	settled := incomingStatus == event.CaptionDescribed || incomingStatus == event.CaptionUnreadable
	return waiting && settled
}

// pdfAdvances reports an unchanged PDF read better than before: stored by its
// name only, as before PDFs were turned on, or with fewer scanned pages waiting
// (#108). A run that read nothing new leaves it, so it never alternates.
func pdfAdvances(incoming, stored event.Event) bool {
	was, now := stored.PDF(), incoming.PDF()
	switch was.Status {
	case event.PDFNone:
		return now.Status != event.PDFNone
	case event.PDFPending:
		return now.Status != event.PDFNone && (now.Status != event.PDFPending || now.PendingPages < was.PendingPages)
	}
	return false
}

// audioAdvances reports an unchanged audio that has just been dealt with, or
// that now waits, after being stored by its name only (#59).
func audioAdvances(incoming, stored event.Event) bool {
	was, now := stored.Audio().Status, incoming.Audio().Status
	switch was {
	case event.AudioNone:
		return now != event.AudioNone
	case event.AudioPending:
		return now == event.AudioTranscribed || now == event.AudioUnreadable
	}
	return false
}

// ReplaceStored overwrites a stored event with ev, masked and embedded
// like any collected one: for text rewritten in place, such as an image
// described again (`cade reindex --captions`).
func (p *Pipeline) ReplaceStored(ctx context.Context, ev event.Event) error {
	ev = privacy.Event(ev, p.redact)
	chunks, err := p.chunksFor(ctx, p.store, ev)
	if err != nil {
		return err
	}
	return p.update(ctx, p.store, ev, chunks, &Report{})
}

func (p *Pipeline) insert(ctx context.Context, writer storage.EventWriter, ev event.Event, chunks []storage.Chunk, report *Report) error {
	inserted, err := writer.SaveEvent(ctx, ev, chunks)
	if err != nil {
		return err
	}
	report.Inserted += boolToInt(inserted)
	report.AlreadyStored += boolToInt(!inserted)
	p.logger.Debug("event ingested", "uid", ev.UID, "source", ev.Source, "inserted", inserted)
	return nil
}

func (p *Pipeline) update(ctx context.Context, writer storage.EventWriter, ev event.Event, chunks []storage.Chunk, report *Report) error {
	if err := writer.UpdateEvent(ctx, ev, chunks); err != nil {
		return err
	}
	report.Updated++
	p.logger.Debug("event updated", "uid", ev.UID, "source", ev.Source)
	return nil
}

// chunksFor splits the event's text into chunks and embeds each; events
// without text get none: they still appear in the timeline, they just
// cannot be found by semantic search (RF2.2). Text already stored with
// chunks (a revisited page, a message cached twice) reuses them instead of
// running the embedder again.
func (p *Pipeline) chunksFor(ctx context.Context, writer storage.EventWriter, ev event.Event) ([]storage.Chunk, error) {
	if ev.Content == "" {
		return nil, nil
	}
	if chunks, found, err := writer.StoredChunksForContent(ctx, ev.Content); err != nil || found {
		return chunks, err
	}
	var chunks []storage.Chunk
	for ordinal, span := range chunking.Split(ev.Content) {
		vector, err := p.embedder.Embed(p.documentPrefix + ev.Content[span.Start:span.End])
		if err != nil {
			return nil, fmt.Errorf("embed chunk %d of %s event %q: %w", ordinal, ev.Source, ev.UID, err)
		}
		chunks = append(chunks, storage.Chunk{Ordinal: ordinal, Start: span.Start, End: span.End, Vector: vector})
	}
	return chunks, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
