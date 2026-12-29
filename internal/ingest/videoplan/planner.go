// Package videoplan reads the videos of a run before the file collector does
// (#60): their pictures while the vision model is loaded, then their sound
// while the speech model is, so the two never add up in memory.
package videoplan

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/framesample"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/videofile"
)

// Store is what planning reads from the database.
type Store interface {
	IsForgotten(ctx context.Context, uid string) (bool, error)
	StoredEvent(ctx context.Context, uid string) (event.Event, bool, error)
	storage.VideoIndex
}

// Settings are the limits of one video and of one run.
type Settings struct {
	MaxBytes    int64
	MaxDuration time.Duration
	Budget      framesample.Budget
	MaxPerRun   int
}

// Tally counts what planning did with the videos of a run.
type Tally struct {
	Read       int
	Reused     int
	Pending    int
	Unreadable int
}

// Planner decides, file by file, what the collector stores for each video.
type Planner struct {
	store    Store
	reader   videofile.Reader
	settings Settings
	logger   *slog.Logger
	readings ingest.VideoReadings
	// admitted are the videos the models worked on: one read by both counts
	// once towards the run's limit.
	admitted map[string]bool
	planned  int
}

// NewPlanner plans against store.
//
//	planner := videoplan.NewPlanner(store, videofile.DecoderReader{}, settings, logger)
//	err := planner.Plan(ctx, directory, planner.Frames(describer))
func NewPlanner(store Store, reader videofile.Reader, settings Settings, logger *slog.Logger) *Planner {
	return &Planner{store: store, reader: reader, settings: settings, logger: logger, readings: ingest.VideoReadings{}, admitted: map[string]bool{}}
}

// Readings are the videos planned so far, for the file collector.
func (p *Planner) Readings() ingest.VideoReadings { return p.readings }

// Planned is how many times a video was dealt with, once for each track, for
// a progress line.
func (p *Planner) Planned() int { return p.planned }

// Tally is what the run did so far.
func (p *Planner) Tally() Tally {
	var tally Tally
	for path, reading := range p.readings {
		switch {
		case reading.Video.Status == event.VideoUnreadable:
			tally.Unreadable++
		case p.admitted[path]:
			tally.Read++
		case waits(reading):
			tally.Pending++
		default:
			tally.Reused++
		}
	}
	return tally
}

func waits(reading ingest.VideoReading) bool {
	return reading.Video.FramesStatus == event.CaptionPending || reading.Speech.Status == event.AudioPending
}

// Track is what one stage of a run reads from the videos: Frames or the speech.
type Track interface {
	// settled says reading has this track, or that it cannot be read.
	settled(reading ingest.VideoReading) bool
	// borrow copies the track from a reading of the same video.
	borrow(from ingest.VideoReading, to *ingest.VideoReading)
	// wait leaves the track for a next run.
	wait(to *ingest.VideoReading)
	// read fills the track from an open video. An error is a failure of the
	// model or a cancelled run: what is wrong with a file costs that file.
	read(ctx context.Context, opened openedVideo, to *ingest.VideoReading) error
}

// openedVideo is a video being read; path names it in the debug log.
type openedVideo struct {
	videofile.Video
	path string
}

// Directory is a folder of the file source: Files is Root opened, seen through
// the same filters as the file collector.
type Directory struct {
	Files   fs.FS
	Root    string
	Options filesource.Options
}

// Plan reads track from the videos of directory.
func (p *Planner) Plan(ctx context.Context, directory Directory, track Track) error {
	return p.visitUnsettled(ctx, directory, track, func(video candidate) error {
		if err := p.planVideo(ctx, video, track); err != nil {
			return fmt.Errorf("read video %q: %w", video.absolutePath, err)
		}
		return nil
	})
}

// CountUnsettled is how many videos of directory Plan will look at, without
// reading any.
func (p *Planner) CountUnsettled(ctx context.Context, directory Directory, track Track) (int, error) {
	count := 0
	err := p.visitUnsettled(ctx, directory, track, func(candidate) error {
		count++
		return nil
	})
	return count, err
}

// candidate is a video file without a stored track.
type candidate struct {
	files        fs.FS
	path         string
	absolutePath string
	size         int64
}

func (p *Planner) visitUnsettled(ctx context.Context, directory Directory, track Track, visit func(candidate) error) error {
	return filesource.Walk(ctx, directory.Files, directory.Root, directory.Options, func(path string, entry fs.DirEntry) error {
		if !videofile.IsVideo(path) {
			return nil
		}
		absolutePath := event.FilePathUnder(directory.Root, path)
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat %q: %w", absolutePath, err)
		}
		settled, err := p.alreadySettled(ctx, absolutePath, info, track)
		if err != nil || settled {
			return err
		}
		return visit(candidate{files: directory.Files, path: path, absolutePath: absolutePath, size: info.Size()})
	})
}

// alreadySettled skips, without reading the file, a video stored at this
// version with track, and a forgotten one.
func (p *Planner) alreadySettled(ctx context.Context, absolutePath string, info fs.FileInfo, track Track) (bool, error) {
	uid := event.StableID(event.SourceFile, absolutePath)
	if forgotten, err := p.store.IsForgotten(ctx, uid); err != nil || forgotten {
		return forgotten, err
	}
	stored, known, err := p.store.StoredEvent(ctx, uid)
	if err != nil || !known {
		return false, err
	}
	revision, _ := stored.Revision()
	reading := ingest.VideoReading{Video: stored.Video(), Speech: stored.Audio()}
	return revision == info.ModTime().UnixNano() && settledIn(reading, track), nil
}

func settledIn(reading ingest.VideoReading, track Track) bool {
	switch reading.Video.Status {
	case event.VideoUnreadable:
		return true
	case event.VideoRead:
		return track.settled(reading)
	}
	return false
}

// planVideo gives video its track: from a copy, from the file, or later.
func (p *Planner) planVideo(ctx context.Context, video candidate, track Track) error {
	reading, err := p.readingOf(ctx, video)
	if err != nil {
		return err
	}
	p.borrowFromCopy(&reading, track)
	switch {
	case settledIn(reading, track):
	case !p.admit(video.absolutePath):
		track.wait(&reading)
	default:
		if err := p.readTrack(ctx, video, track, &reading); err != nil {
			return err
		}
	}
	reading.Text, reading.Video.PartStarts = event.VideoText(reading.Video.Frames, reading.Speech)
	p.readings[video.absolutePath] = reading
	p.planned++
	return nil
}

// readingOf is what is known of a video so far: from the other stage of this
// run, or from the store, by its content.
func (p *Planner) readingOf(ctx context.Context, video candidate) (ingest.VideoReading, error) {
	if reading, planned := p.readings[video.absolutePath]; planned {
		return reading, nil
	}
	if video.size > p.settings.MaxBytes {
		return p.unreadable(video, fmt.Errorf("%d bytes, limit %d", video.size, p.settings.MaxBytes)), nil
	}
	if !p.admits(video.absolutePath) {
		// Hashing every video that waits would read gigabytes on each run.
		return ingest.VideoReading{Video: event.Video{Status: event.VideoRead}}, nil
	}
	hash, err := hashOf(ctx, video.files, video.path)
	if ctx.Err() != nil {
		return ingest.VideoReading{}, ctx.Err()
	}
	if err != nil {
		return p.unreadable(video, err), nil
	}
	return p.knownByContent(ctx, hash)
}

func (p *Planner) knownByContent(ctx context.Context, hash string) (ingest.VideoReading, error) {
	watched, known, err := p.store.WatchedVideo(ctx, hash)
	if err != nil {
		return ingest.VideoReading{}, err
	}
	if !known {
		return ingest.VideoReading{Video: event.Video{SHA256: hash, Status: event.VideoRead}}, nil
	}
	return ingest.VideoReading{Video: watched.Video, Speech: watched.Speech}, nil
}

// borrowFromCopy reuses what this run read from another file with the same
// video, which is not in the store yet.
func (p *Planner) borrowFromCopy(reading *ingest.VideoReading, track Track) {
	if reading.Video.SHA256 == "" || settledIn(*reading, track) {
		return
	}
	for _, other := range p.readings {
		if other.Video.SHA256 == reading.Video.SHA256 && settledIn(other, track) {
			track.borrow(other, reading)
			return
		}
	}
}

func (p *Planner) admits(absolutePath string) bool {
	return p.admitted[absolutePath] || len(p.admitted) < p.settings.MaxPerRun
}

func (p *Planner) admit(absolutePath string) bool {
	if !p.admits(absolutePath) {
		return false
	}
	p.admitted[absolutePath] = true
	return true
}

func (p *Planner) readTrack(ctx context.Context, video candidate, track Track, reading *ingest.VideoReading) error {
	file, err := openFile(video.files, video.path)
	if err != nil {
		*reading = p.unreadable(video, err)
		return nil
	}
	defer file.Close()
	opened, err := p.reader.Open(file, video.size)
	if err == nil && opened.Duration() > p.settings.MaxDuration {
		err = fmt.Errorf("%v long, limit %v", opened.Duration(), p.settings.MaxDuration)
	}
	if err != nil {
		*reading = p.unreadable(video, err)
		return nil
	}
	return track.read(ctx, openedVideo{Video: opened, path: video.absolutePath}, reading)
}

func (p *Planner) unreadable(video candidate, reason error) ingest.VideoReading {
	p.logger.Debug("video not read", "path", video.absolutePath, "reason", reason.Error())
	return ingest.VideoReading{Video: event.Video{Status: event.VideoUnreadable}}
}
