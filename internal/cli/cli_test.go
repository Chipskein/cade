package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/buildinfo"
	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/dbkey"
	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/idbmap"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/lanlink"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/modeldaemon"
	"github.com/chipskein/cade/internal/pacing"
	"github.com/chipskein/cade/internal/pdffile"
	"github.com/chipskein/cade/internal/queryplan"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/sshlink"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/timeline"
	"github.com/chipskein/cade/internal/transcription"
	"github.com/chipskein/cade/internal/webstore"
)

var cliNow = time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)

var sampleCommit = event.Event{
	UID: "c1", Source: event.SourceGit, Timestamp: cliNow.Add(-2 * time.Hour), Content: "Fix login",
	Metadata: event.Metadata{"repository": "/src/app", "hash": "abcdef1234567"},
}

// FakeCollector emits a fixed list of events for any target.
type FakeCollector struct {
	Events []event.Event
}

func (f FakeCollector) CollectEvents(_ context.Context, emit ingest.EmitFunc) error {
	for _, ev := range f.Events {
		if err := emit(ev); err != nil {
			return err
		}
	}
	return nil
}

// fakeWorld bundles the fakes behind one Toolkit so tests can inspect them.
type fakeWorld struct {
	// removedFiles are what RemoveFile deleted.
	removedFiles []string
	// teamsPictures are what the browser's cache holds for Teams.
	teamsPictures map[string][]byte
	store         *testfakes.FakeEventStore
	embedder      *testfakes.FakeEmbedder
	generator     *testfakes.FakeGenerator
	cfg           config.Config
	embedderLoads int
	// generatorLoads counts loads; generatorLoadError fails them.
	generatorLoads     int
	generatorLoadError error
	writtenConfig      string
	writtenCfg         config.Config
	language           Language
	dateOrder          timeline.DateOrder
	// files, stdin and database back init and doctor.
	files testfakes.FakeFileSystem
	stdin string
	// interactive makes stderr a terminal, so questions are asked.
	interactive bool
	// preview, when set, makes stdout a terminal that draws pictures with it.
	preview  func(path string) string
	database storage.DatabaseState
	build    buildinfo.Info
	// realFiles makes the file source walk files with the real collector;
	// describer backs the vision model, and describerOpenAtEmbedderLoad
	// records whether it was still loaded when the embedder loaded.
	realFiles                   bool
	describer                   *testfakes.FakeImageDescriber
	describerLoads              int
	describerOpenAtEmbedderLoad bool
	// transcriber backs the speech model, and transcriberOpenAtEmbedderLoad
	// tells whether the two were ever in memory together.
	transcriber                   *testfakes.FakeTranscriber
	videoReader                   *testfakes.FakeVideoReader
	transcriberLoads              int
	transcriberOpenAtEmbedderLoad bool
	// faceFinder backs the face models, loaded faceFinderLoads times.
	faceFinder      *testfakes.FakeFaceFinder
	faceFinderLoads int
	// runState, runLock, processes and pacingClock back the ingest run
	// tools; detached makes this process the one `ingest start` started.
	runState     *testfakes.FakeRunStateFile
	runLock      *testfakes.FakeIngestLock
	processes    *testfakes.FakeProcesses
	stopRequests *testfakes.FakeStopRequests
	pacingClock  *testfakes.FakePacingClock
	detached     bool
	// loadedEmbedding and loadedGeneration are the settings the models
	// were last loaded with.
	loadedEmbedding config.EmbeddingConfig
	// indexedDBRecords, when set, are what the fake IndexedDB reader
	// returns instead of its Teams-like record.
	indexedDBRecords []webstore.Record
	// otherStores are readers of other storages, tried before IndexedDB.
	otherStores webstore.Readers
	// readerSources are the sources each StoreReaders call was given.
	readerSources []config.SourcesConfig
	// encrypted makes the database encrypted, with its key looked for in
	// keyVault; openedKey is what the store was opened or inspected
	// with, and openError fails the open (#111).
	encrypted bool
	keyVault  *testfakes.FakeKeyVault
	openedKey []byte
	openError error
	// noVault makes the system one without a key store; encryptedCopies
	// are the copies whose header is encrypted; replacements record the
	// keys each conversion was asked for, and replaceError fails it.
	noVault         bool
	encryptedCopies map[string]bool
	replacements    []keyReplacement
	replaceError    error
	passphrases     *testfakes.FakePassphraseTerminal
	env             map[string]string
	// daemonEndpoint and daemonLock back `cade daemon`; identifyError fails
	// the look at the model files.
	daemonEndpoint *testfakes.FakeLocalEndpoint
	daemonLock     *testfakes.FakeIngestLock
	identifyError  error
	// daemonClock paces the waits for the daemon.
	daemonClock pacing.Clock
	// ssh reaches another computer; openReal, when set, opens a real
	// database instead of store (#124).
	ssh sshlink.Starter
	lan lanlink.Network
	// drawn is the byte the random source repeats.
	drawn    string
	openReal func(ctx context.Context) (storage.EventStore, error)
}

// keyReplacement is one ReplaceDatabaseKey call.
type keyReplacement struct {
	path, backup   string
	oldKey, newKey []byte
}

func newFakeWorld() *fakeWorld {
	cfg := config.Defaults()
	cfg.Sources.GitRepositories = []string{"/repo"}
	return &fakeWorld{
		store: testfakes.NewFakeEventStore(), embedder: &testfakes.FakeEmbedder{},
		generator: &testfakes.FakeGenerator{}, cfg: cfg, drawn: "k", files: testfakes.NewFakeFileSystem(),
		runState: &testfakes.FakeRunStateFile{}, runLock: &testfakes.FakeIngestLock{}, processes: &testfakes.FakeProcesses{StartedPID: 4321},
		stopRequests: &testfakes.FakeStopRequests{},
		pacingClock:  &testfakes.FakePacingClock{Current: cliNow},
		keyVault:     &testfakes.FakeKeyVault{Place: "the fake vault"},
		passphrases:  &testfakes.FakePassphraseTerminal{}, env: map[string]string{},
		daemonEndpoint: &testfakes.FakeLocalEndpoint{}, daemonLock: &testfakes.FakeIngestLock{},
		daemonClock: &testfakes.FakePacingClock{Current: cliNow},
	}
}

func (w *fakeWorld) toolkit() Toolkit {
	return Toolkit{
		DefaultConfigPath: func() (string, error) { return "/cfg/config.json", nil },
		LoadConfig:        func(string) (config.Config, error) { return w.cfg, nil },
		WriteConfig:       w.writeConfig,
		OpenStore:         w.openStore,
		InspectDatabase:   w.inspectDatabase,
		DatabaseEncrypted: w.databaseEncrypted,
		DatabaseKeys:      func(context.Context, string, string) dbkey.Search { return dbkey.Search{w.keyVault} },
		KeyVault:          w.vault,
		ReplaceDatabaseKey: func(_ context.Context, path string, oldKey, newKey []byte, backup string) error {
			w.replacements = append(w.replacements, keyReplacement{path: path, backup: backup, oldKey: oldKey, newKey: newKey})
			return w.replaceError
		},
		PassphraseTerminal: w.passphrases,
		Random:             strings.NewReader(strings.Repeat(w.drawn, 64)),
		Getenv:             func(name string) string { return w.env[name] },
		RootFS:             w.files,
		HomeDir:            func() (string, error) { return "/home/ana", nil },
		Stdin:              strings.NewReader(w.stdin),
		StderrIsTerminal:   w.interactive,
		StdoutIsTerminal:   w.preview != nil,
		RenderImagePreview: w.preview,
		Build:              w.build,
		LoadEmbedder: func(settings config.EmbeddingConfig, _ *slog.Logger) (ClosableEmbedder, error) {
			w.embedderLoads++
			w.loadedEmbedding = settings
			w.describerOpenAtEmbedderLoad = w.describerLoads > 0 && !w.describer.Closed
			w.transcriberOpenAtEmbedderLoad = w.transcriberLoads > 0 && !w.transcriber.Closed
			return w.embedder, nil
		},
		LoadImageDescriber: func(config.ModelConfig, config.VisionConfig, *slog.Logger) (imagecaption.ClosableDescriber, error) {
			w.describerLoads++
			return w.describer, nil
		},
		LoadGenerator: w.loadGenerator,
		TeamsPictures: func(context.Context, string) (map[string][]byte, error) { return w.teamsPictures, nil },
		RemoveFile:    w.removeFile,
		Sources:       w.sources,
		PDFReader:     pdffile.ExtractorReader{},
		AudioReader:   audiofile.DecoderReader{},
		VideoReader:   w.videoReader,
		LoadTranscriber: func(config.AudioConfig, *slog.Logger) (transcription.ClosableTranscriber, error) {
			w.transcriberLoads++
			return w.transcriber, nil
		},
		LoadFaceFinder: w.loadFaceFinder,
		StoreReaders:   w.storeReaders,
		SchemaFiles:    idbmap.OSSchemaFiles{},
		Now:            func() time.Time { return cliNow },
		Language:       w.language,
		DateOrder:      w.dateOrder,
		IngestRuns: IngestRunTools{State: w.runState, Lock: w.runLock, LogPath: "/state/cade/ingest.log", Processes: w.processes,
			Stops: w.stopRequests, Clock: w.pacingClock, Detached: w.detached, PID: 1234},
		Daemon: DaemonTools{Endpoint: w.daemonEndpoint, Lock: w.daemonLock, LogPath: "/state/cade/daemon.log", Processes: w.processes,
			Clock: w.daemonClock, After: modeldaemon.SystemAfterFunc, Identify: w.identifyFake, PID: 1234},
		Sync: SyncTools{SSH: w.ssh, LAN: w.lan, Hostname: func() (string, error) { return "fake-host", nil }},
	}
}

func (w *fakeWorld) openStore(ctx context.Context, _ string, key []byte, _ func(string)) (storage.EventStore, error) {
	w.openedKey = key
	if w.openError != nil {
		return nil, w.openError
	}
	if w.openReal != nil {
		return w.openReal(ctx)
	}
	return w.store, nil
}

// inspectDatabase fails with openError only for a key, as the real one
// reports an encrypted database without one as Unreadable.
func (w *fakeWorld) inspectDatabase(_ context.Context, _ string, key []byte) (storage.DatabaseState, error) {
	w.openedKey = key
	if key == nil {
		return w.database, nil
	}
	return w.database, w.openError
}

// databaseEncrypted answers for the database and its copies.
func (w *fakeWorld) databaseEncrypted(path string) (bool, error) {
	if encrypted, isCopy := w.encryptedCopies[path]; isCopy {
		return encrypted, nil
	}
	return w.encrypted, nil
}

func (w *fakeWorld) vault(context.Context, string) dbkey.KeyVault {
	if w.noVault {
		return nil
	}
	return w.keyVault
}

// removeFile deletes from the fake filesystem, recording what it deleted.
func (w *fakeWorld) removeFile(path string) error {
	w.removedFiles = append(w.removedFiles, path)
	delete(w.files.MapFS, rootfs.Name(path))
	return nil
}

func (w *fakeWorld) writeConfig(path string, cfg config.Config) error {
	w.writtenConfig, w.writtenCfg = path, cfg
	return nil
}

func (w *fakeWorld) loadGenerator(config.ModelConfig, *slog.Logger) (LoadedGenerator, error) {
	w.generatorLoads++
	if w.generatorLoadError != nil {
		return nil, w.generatorLoadError
	}
	return w.generator, nil
}

func (w *fakeWorld) sources(cfg config.Config, readings ingest.FileReadings) []ingest.SourceSpec {
	collector := FakeCollector{Events: []event.Event{sampleCommit}}
	newCollector := func(string) (ingest.EventCollector, error) { return collector, nil }
	newFileCollector := newCollector
	if w.realFiles {
		// The root is made absolute as in production, so it names the
		// same files as the image planner on Windows too (#54).
		newFileCollector = func(root string) (ingest.EventCollector, error) {
			absolute, err := filepath.Abs(root)
			if err != nil {
				return nil, err
			}
			files, err := fs.Sub(w.files, rootfs.Name(absolute))
			opts := filesource.OptionsFor(cfg.Sources, readings.Captions)
			opts.PDFs, opts.Audios, opts.Videos = readings.PDFs, readings.Audios, readings.Videos
			return filesource.NewCollector(files, absolute, opts), err
		}
	}
	return []ingest.SourceSpec{
		{Name: "git", DefaultTargets: cfg.Sources.GitRepositories, NewCollector: newCollector},
		{Name: "file", DefaultTargets: cfg.Sources.Directories, NewCollector: newFileCollector},
		{Name: "teams", DefaultTargets: cfg.Sources.TeamsIndexedDBDirs, NewCollector: newCollector},
	}
}

func (w *fakeWorld) run(args ...string) (int, string, string) {
	return w.runContext(context.Background(), args...)
}

func (w *fakeWorld) runContext(ctx context.Context, args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := Run(ctx, args, &stdout, &stderr, w.toolkit())
	return code, stdout.String(), stderr.String()
}

func TestRunWithoutCommandPrintsUsage(t *testing.T) {
	code, _, stderr := newFakeWorld().run()
	if code != 2 || !strings.Contains(stderr, "Uso:") {
		t.Fatalf("expected usage with exit 2, got %d %q", code, stderr)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	code, _, stderr := newFakeWorld().run("dance")
	if code != 2 || !strings.Contains(stderr, `"dance"`) {
		t.Fatalf("expected unknown command error, got %d %q", code, stderr)
	}
}

func TestInitWritesConfigAtGivenPath(t *testing.T) {
	world := newFakeWorld()
	code, stdout, _ := world.run("--config", "/tmp/x.json", "init")
	if code != 0 || world.writtenConfig != "/tmp/x.json" || !strings.Contains(stdout, "/tmp/x.json") {
		t.Fatalf("expected config written to /tmp/x.json, got %d %q %q", code, world.writtenConfig, stdout)
	}
}

func TestIngestUsesConfiguredTargetsAndReports(t *testing.T) {
	world := newFakeWorld()
	code, stdout, stderr := world.run("ingest", "git")
	if code != 0 || len(world.store.Events) != 1 || !strings.Contains(stdout, "git      /repo: 1 novo, 0 atualizados, 0 já existentes (1 lido)") {
		t.Fatalf("expected one ingested commit, got %d %q %q", code, stdout, stderr)
	}
}

func TestIngestAllLoadsEmbedderOnce(t *testing.T) {
	world := newFakeWorld()
	world.cfg.Sources.Directories = []string{"/notes"}
	world.run("ingest", "all")
	if world.embedderLoads != 1 || !world.embedder.Closed || !world.store.Closed {
		t.Fatalf("expected one embedder load and everything closed, got %d loads", world.embedderLoads)
	}
}

func TestIngestWithoutTargetsFailsBeforeLoadingModel(t *testing.T) {
	world := newFakeWorld()
	code, _, stderr := world.run("ingest", "file")
	if code != 1 || world.embedderLoads != 0 || !strings.Contains(stderr, "nenhum alvo") {
		t.Fatalf("expected fast failure, got %d, %d loads, %q", code, world.embedderLoads, stderr)
	}
}

func TestIngestUnknownSource(t *testing.T) {
	code, _, stderr := newFakeWorld().run("ingest", "teams")
	if code != 1 || !strings.Contains(stderr, `"teams"`) {
		t.Fatalf("expected unknown source error, got %d %q", code, stderr)
	}
}

func TestIngestRequiresSource(t *testing.T) {
	if code, _, _ := newFakeWorld().run("ingest"); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
}

func TestTimelineShowsEventsWithSource(t *testing.T) {
	world := newFakeWorld()
	world.run("ingest", "git")
	code, stdout, _ := world.run("timeline", "hoje")
	if code != 0 || !strings.Contains(stdout, "10:00  [git]     Fix login  (app abcdef12)") {
		t.Fatalf("expected the commit in today's timeline, got %d %q", code, stdout)
	}
}

func TestTimelineEmptyDaySaysSo(t *testing.T) {
	code, stdout, _ := newFakeWorld().run("timeline", "2026-01-01")
	if code != 0 || !strings.Contains(stdout, "Nenhum evento em 2026-01-01") {
		t.Fatalf("expected empty-day message, got %d %q", code, stdout)
	}
}

func TestTimelineRejectsTooManyDates(t *testing.T) {
	if code, _, _ := newFakeWorld().run("timeline", "hoje", "hoje", "hoje"); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
}

func TestAskPrintsAnswerAndCitedSources(t *testing.T) {
	world := newFakeWorld()
	world.store.SearchResults = []storage.ScoredEvent{{Event: sampleCommit, Distance: 0.1}}
	world.generator.Reply = "Você corrigiu o login [1]."
	code, stdout, _ := world.run("ask", "o que fiz?")
	if code != 0 || !strings.Contains(stdout, "Você corrigiu o login [1].") || !strings.Contains(stdout, "Fontes citadas:\n  [1] [git]") {
		t.Fatalf("expected answer with cited source, got %d %q", code, stdout)
	}
}

func TestAskNotFound(t *testing.T) {
	code, stdout, _ := newFakeWorld().run("ask", "receita de bolo?")
	if code != 0 || !strings.Contains(stdout, "Não encontrei informação") {
		t.Fatalf("expected not-found message, got %d %q", code, stdout)
	}
}

func TestAskPassesFilters(t *testing.T) {
	world := newFakeWorld()
	world.run("ask", "--source", "browser", "--from", "ontem", "o que li?")
	query := world.store.LastQuery
	if query.Source != event.SourceBrowser || !query.From.Equal(time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)) || !query.To.Equal(time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected browser filter from yesterday through today, got %+v", query)
	}
}

// Regression: "ontem" in the question used to be matched only by meaning,
// returning a months-old message that contained the word "ontem".
func TestAskResolvesDateInQuestion(t *testing.T) {
	world := newFakeWorld()
	_, _, stderr := world.run("ask", "o que a Ana me passou ontem?")
	query := world.store.LastQuery
	if !query.From.Equal(time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)) || !query.To.Equal(time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected yesterday's range, got %s..%s", query.From, query.To)
	}
	if !strings.Contains(stderr, "Entendi: responder · 2026-09-25") {
		t.Fatalf("expected the plan to be announced, got %q", stderr)
	}
}

func TestAskFlagsOverrideDetectedDate(t *testing.T) {
	world := newFakeWorld()
	world.run("ask", "--from", "2026-09-01", "--to", "2026-09-02", "o que fiz ontem?")
	if !world.store.LastQuery.From.Equal(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected the flags to win, got %s", world.store.LastQuery.From)
	}
}

func TestAskNoFilters(t *testing.T) {
	world := newFakeWorld()
	world.generator.StructuredReply = `{"tipo": "listar", "periodo": "ontem", "fonte": "teams", "pessoas": ["Ana"], "direcao": null, "assunto": null}`
	_, _, stderr := world.run("ask", "--no-filters", "o que fiz ontem?")
	if !world.store.LastQuery.From.IsZero() || world.store.LastQuery.Source != "" || !strings.Contains(stderr, "sem filtros") {
		t.Fatalf("expected an unfiltered search, got %+v / %q", world.store.LastQuery, stderr)
	}
}

func TestAskFallsBackWhenPlanIsInvalid(t *testing.T) {
	world := newFakeWorld()
	world.generator.StructuredReply = "{broken"
	code, _, _ := world.run("ask", "o que fiz ontem?")
	if code != 0 || !world.store.LastQuery.From.Equal(time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected an answer with the deterministic date, got %d / %+v", code, world.store.LastQuery)
	}
}

func TestDescribePlan(t *testing.T) {
	query := queryplan.Query{Mode: queryplan.ModeList, Topic: "redis", Source: event.SourceTeams,
		Criteria: listing.Criteria{Direction: listing.Received, People: []string{"Ana"}}}
	if got := describeQuery(query, Portuguese); got != "listar · teams · pessoas: Ana · recebidas · assunto: redis" {
		t.Fatalf("unexpected description %q", got)
	}
}

func TestDescribePlanWithTheGraphFields(t *testing.T) {
	query := queryplan.Query{Mode: queryplan.ModeAnswer, Entities: []string{"João"}, Modality: entity.TypeImage, Related: true,
		Criteria: listing.Criteria{People: []string{"Pedro"}}}
	if got := describeQuery(query, English); got != "answer · people: Pedro · images · appearing: João · related" {
		t.Fatalf("unexpected description %q", got)
	}
}

// The folder is read from the question with the home of the toolkit.
func TestAskAnnouncesTheFolderFilter(t *testing.T) {
	world := newFakeWorld()
	world.generator.StructuredReply = `{"tipo": "responder", "periodo": null, "fonte": null, "pessoas": [], "direcao": null, "assunto": "imagens", "status": null}`
	code, _, stderr := world.run("ask", "Na pasta ~/Documents liste imagens")
	if code != 0 || !strings.Contains(stderr, "file · pasta: /home/ana/Documents · assunto: imagens") {
		t.Fatalf("expected the folder announced, got %d / %q", code, stderr)
	}
}

func TestAskRequiresQuestion(t *testing.T) {
	if code, _, _ := newFakeWorld().run("ask"); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
}

func TestExitCodeForInterruption(t *testing.T) {
	var stderr strings.Builder
	if code := exitCode(fmt.Errorf("generate: %w", context.Canceled), &stderr, Portuguese); code != 130 || stderr.String() != "interrompido\n" {
		t.Fatalf("expected 130 and interrompido, got %d %q", code, stderr.String())
	}
}

func TestExitCodeReportsError(t *testing.T) {
	var stderr strings.Builder
	if code := exitCode(errors.New("boom"), &stderr, Portuguese); code != 1 || stderr.String() != "erro: boom\n" {
		t.Fatalf("expected exit 1 with message, got %d %q", code, stderr.String())
	}
}

func TestForgetRemovesOnlyThatSource(t *testing.T) {
	world := newFakeWorld()
	world.store.Events = []event.Event{sampleCommit, {UID: "f", Source: event.SourceFile}}
	code, stdout, _ := world.run("forget", "git")
	if code != 0 || len(world.store.Events) != 1 || !strings.Contains(stdout, "git: 1 evento removido") {
		t.Fatalf("expected only git removed, got %d %q with %d left", code, stdout, len(world.store.Events))
	}
}

func TestForgetRejectsUnknownSource(t *testing.T) {
	world := newFakeWorld()
	world.store.Events = []event.Event{sampleCommit}
	code, _, stderr := world.run("forget", "slack")
	if code != 1 || len(world.store.Events) != 1 || !strings.Contains(stderr, `"slack"`) {
		t.Fatalf("expected rejection without deleting, got %d %q", code, stderr)
	}
}

func TestForgetRequiresOneSource(t *testing.T) {
	if code, _, _ := newFakeWorld().run("forget"); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
}

func TestForgetMatchNeedsYesOutsideTerminal(t *testing.T) {
	world := newFakeWorld()
	world.store.Events = []event.Event{{UID: "match-me", Source: event.SourceTeams, Content: "private phrase", Timestamp: time.Now()}}
	code, stdout, _ := world.run("forget", "--match", "private")
	if code != 1 || len(world.store.Events) != 1 || !strings.Contains(stdout, "match-me") {
		t.Fatalf("expected review with no deletion, got %d %q and %d events", code, stdout, len(world.store.Events))
	}
}

func teamsEvent(uid string, sentByMe string, kind string) event.Event {
	return event.Event{UID: uid, Source: event.SourceTeams, Timestamp: time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC),
		Content: uid + ": oi", Metadata: event.Metadata{"sent_by_me": sentByMe, "conversation_kind": kind}}
}

func dayOfTeamsMessages(world *fakeWorld) {
	fromAna, fromIanne := teamsEvent("ana-msg", "false", "chat"), teamsEvent("ianne-msg", "false", "chat")
	fromAna.Metadata["sender"], fromIanne.Metadata["sender"] = "Ana Prado - Atlas", "Ianne Rocha - Atlas"
	world.store.Events = []event.Event{fromAna, fromIanne, teamsEvent("enviada", "true", "chat"), sampleCommit}
}

// Regression: "da Ana" was ignored and all 94 received messages were listed.
func TestAskListsFilteredEventsWithoutEmbedder(t *testing.T) {
	world := newFakeWorld()
	dayOfTeamsMessages(world)
	world.generator.StructuredReply = `{"tipo": "listar", "periodo": "ontem", "fonte": "teams", "pessoas": ["Ana"], "direcao": "recebidas", "assunto": null}`
	code, stdout, stderr := world.run("ask", "Me retorne todas as mensagens de ontem que eu recebi da Ana")
	if code != 0 || world.embedderLoads != 0 || !strings.Contains(stderr, "Filtrando por pessoa: ana") {
		t.Fatalf("expected a person-filtered listing without the embedder, got %d, %d loads, %q", code, world.embedderLoads, stderr)
	}
	if !strings.Contains(stdout, "ana-msg") || strings.Contains(stdout, "ianne-msg") || strings.Contains(stdout, "enviada") || strings.Contains(stdout, "Fix login") {
		t.Fatalf("expected only Ana's message, got:\n%s", stdout)
	}
}

// A listing the rules read needs neither model.
func TestAskListReadByRulesLoadsNoModel(t *testing.T) {
	world := newFakeWorld()
	dayOfTeamsMessages(world)
	code, stdout, stderr := world.run("ask", "liste as mensagens de ontem")
	if code != 0 || world.generatorLoads != 0 || world.embedderLoads != 0 || !strings.Contains(stdout, "ana-msg") {
		t.Fatalf("expected a listing without models, got %d, %d/%d loads, %q %q", code, world.generatorLoads, world.embedderLoads, stdout, stderr)
	}
}

func TestAskStopsWhenGeneratorDoesNotLoad(t *testing.T) {
	world := newFakeWorld()
	world.generatorLoadError = errors.New("model file missing")
	code, _, stderr := world.run("ask", "o que a Ana me pediu?")
	if code != 1 || !strings.Contains(stderr, "model file missing") {
		t.Fatalf("expected the load error, got %d %q", code, stderr)
	}
}

func TestAskListingWithoutPeriodAnswersInstead(t *testing.T) {
	world := newFakeWorld()
	world.generator.StructuredReply = `{"tipo": "listar", "periodo": null, "fonte": "teams", "pessoas": [], "direcao": null, "assunto": null}`
	world.run("ask", "as mensagens sobre deploy")
	if world.embedderLoads != 1 || world.store.LastQuery.Source != event.SourceTeams {
		t.Fatalf("expected a semantic search restricted to teams, got %d loads / %+v", world.embedderLoads, world.store.LastQuery)
	}
}

// An unknown name ("CEP" read as a person) filters as text instead of
// being dropped, which listed the whole day.
func TestAskUnknownPersonFiltersListingAsText(t *testing.T) {
	world := newFakeWorld()
	dayOfTeamsMessages(world)
	world.generator.StructuredReply = `{"tipo": "listar", "periodo": "ontem", "fonte": null, "pessoas": ["CEP"], "direcao": null, "assunto": null}`
	_, stdout, stderr := world.run("ask", "tudo sobre o CEP ontem")
	if !strings.Contains(stderr, "buscando como texto: CEP") || strings.Contains(stdout, "ana-msg") {
		t.Fatalf("expected CEP searched as text, got %q / %q", stderr, stdout)
	}
}

// storeReaders builds the world's readers, remembering the sources given.
func (w *fakeWorld) storeReaders(sources config.SourcesConfig) (webstore.Readers, error) {
	w.readerSources = append(w.readerSources, sources)
	return append(append(webstore.Readers{}, w.otherStores...), worldIndexedDB{w}), nil
}
