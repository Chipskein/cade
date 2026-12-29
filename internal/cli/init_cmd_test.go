package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/testfakes"
)

// fakeMachine has two browser profiles, a Teams cache and three
// repositories under ~/src, one of them in node_modules.
func fakeMachine() testfakes.FakeFileSystem {
	return testfakes.NewFakeFileSystem().
		AddFile("/home/ana/.config/google-chrome/Default/History", "").
		AddDir("/home/ana/.config/google-chrome/Default/IndexedDB/https_teams.microsoft.com_0.indexeddb.leveldb").
		AddFile("/home/ana/.mozilla/firefox/x1.default/places.sqlite", "").
		AddDir("/home/ana/src/api/.git").
		AddDir("/home/ana/src/web/.git").
		AddDir("/home/ana/src/web/node_modules/lib/.git")
}

func initWorld(stdin string) *fakeWorld {
	world := newFakeWorld()
	world.files, world.stdin = fakeMachine(), stdin
	return world
}

func TestInitWithoutAnswersTakesDefaults(t *testing.T) {
	world := initWorld("")
	code, stdout, stderr := world.run("init")
	sources := world.writtenCfg.Sources
	want := []string{"~/.config/google-chrome/Default/History", "~/.mozilla/firefox/x1.default/places.sqlite"}
	if code != 0 || !slices.Equal(sources.BrowserHistories, want) {
		t.Fatalf("expected both histories by default, got %d %v %q", code, sources.BrowserHistories, stderr)
	}
	if len(sources.TeamsIndexedDBDirs) != 0 || len(sources.GitRepositories) != 0 || len(sources.Directories) != 0 {
		t.Fatalf("expected no Teams, repositories or folders by default, got %+v", sources)
	}
	for _, pattern := range world.writtenCfg.Tasks.TaskURLPatterns {
		if strings.Contains(pattern, "proj4.me") {
			t.Fatalf("project-specific tracker leaked into init defaults: %q", pattern)
		}
	}
	if !strings.Contains(stdout, "Configuração criada em /cfg/config.json") || !strings.Contains(stdout, "cade doctor") {
		t.Fatalf("expected the summary and next steps, got %q", stdout)
	}
}

func TestInitRecordsEveryAnswer(t *testing.T) {
	world := initWorld("2\nt\n~/src\n1\n~/notas\n/srv/docs\n\n")
	if code, _, stderr := world.run("init"); code != 0 {
		t.Fatalf("expected success, got %d %q", code, stderr)
	}
	sources := world.writtenCfg.Sources
	if !slices.Equal(sources.BrowserHistories, []string{"~/.mozilla/firefox/x1.default/places.sqlite"}) ||
		!slices.Equal(sources.TeamsIndexedDBDirs, []string{"~/.config/google-chrome/Default/IndexedDB/https_teams.microsoft.com_0.indexeddb.leveldb"}) {
		t.Fatalf("expected the second history and the Teams cache, got %+v", sources)
	}
	if !slices.Equal(sources.GitRepositories, []string{"~/src/api"}) || !slices.Equal(sources.Directories, []string{"~/notas", testfakes.SystemPath("/srv/docs")}) {
		t.Fatalf("expected ~/src/api and two folders, got %+v", sources)
	}
}

func TestInitAsksAboutImagesOnlyWithFolders(t *testing.T) {
	world := initWorld("n\n\n\n~/notas\n\ns\n")
	_, stdout, _ := world.run("init")
	if !world.writtenCfg.Sources.Images || !strings.Contains(stdout, "~20 s em CPU") {
		t.Fatalf("expected images on after the cost was shown, got %v %q", world.writtenCfg.Sources.Images, stdout)
	}
	world = initWorld("n\n\n\n\n")
	if _, stdout, _ := world.run("init"); world.writtenCfg.Sources.Images || strings.Contains(stdout, "Descrever as imagens") {
		t.Fatalf("expected no image question without folders, got %q", stdout)
	}
}

func TestInitLeavesImagesOffByDefault(t *testing.T) {
	world := initWorld("n\n\n\n~/notas\n\n")
	if _, _, stderr := world.run("init"); world.writtenCfg.Sources.Images {
		t.Fatalf("expected images off when the question is not answered, got on (%q)", stderr)
	}
}

func TestInitWarnsBeforeOfferingTeams(t *testing.T) {
	_, stdout, _ := initWorld("").run("init")
	warning, offer := strings.Index(stdout, "política de dados"), strings.Index(stdout, "Caches do Teams")
	if warning < 0 || offer < warning {
		t.Fatalf("expected the data policy note before the Teams list, got %q", stdout)
	}
}

func TestInitAsksAgainAfterAnUnclearAnswer(t *testing.T) {
	world := initWorld("9\nn\n")
	_, stdout, _ := world.run("init")
	if !strings.Contains(stdout, "Resposta não entendida.") || len(world.writtenCfg.Sources.BrowserHistories) != 0 {
		t.Fatalf("expected a retry and no histories, got %q %+v", stdout, world.writtenCfg.Sources)
	}
}

func TestInitReportsNothingFound(t *testing.T) {
	world := newFakeWorld()
	world.stdin = "/empty\n"
	_, stdout, _ := world.run("init")
	if strings.Count(stdout, "nenhum encontrado") != 3 || world.writtenCfg.Sources.BrowserHistories == nil {
		t.Fatalf("expected histories, Teams and repositories reported as not found, got %q", stdout)
	}
}

func TestInitRefusesExistingConfig(t *testing.T) {
	world := initWorld("")
	world.files.AddFile("/cfg/config.json", "{}")
	code, _, stderr := world.run("init")
	if code != 1 || world.writtenConfig != "" || !strings.Contains(stderr, "já existe") {
		t.Fatalf("expected a refusal without writing, got %d %q", code, stderr)
	}
}

func TestInitRejectsArguments(t *testing.T) {
	if code, _, _ := initWorld("").run("init", "extra"); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
}

func TestInitInEnglish(t *testing.T) {
	world := initWorld("")
	world.language = English
	_, stdout, _ := world.run("init")
	if !strings.Contains(stdout, "Browser histories:") || !strings.Contains(stdout, "Config written to") || strings.Contains(stdout, "Configuração") {
		t.Fatalf("expected English prompts, got %q", stdout)
	}
}

func TestInitAsksAboutPDFsOnlyWithFolders(t *testing.T) {
	world := initWorld("n\n\n\n~/notas\n\nn\ns\n")
	if _, stdout, _ := world.run("init"); !world.writtenCfg.Sources.PDFs || world.writtenCfg.Sources.Images || !strings.Contains(stdout, "PDFs dessas pastas") {
		t.Fatalf("expected PDFs on and images off, got %+v %q", world.writtenCfg.Sources, stdout)
	}
	world = initWorld("n\n\n\n\n")
	if _, stdout, _ := world.run("init"); world.writtenCfg.Sources.PDFs || strings.Contains(stdout, "PDFs dessas pastas") {
		t.Fatalf("expected no PDF question without folders, got %q", stdout)
	}
}

func TestInitLeavesPDFsOffByDefault(t *testing.T) {
	world := initWorld("n\n\n\n~/notas\n\nn\n")
	if _, _, stderr := world.run("init"); world.writtenCfg.Sources.PDFs {
		t.Fatalf("expected PDFs off when the question is not answered, got on (%q)", stderr)
	}
}

func TestInitAsksAboutAudiosOnlyWithFolders(t *testing.T) {
	world := initWorld("n\n\n\n~/notas\n\nn\nn\ns\n")
	if _, stdout, _ := world.run("init"); !world.writtenCfg.Sources.Audio || world.writtenCfg.Sources.PDFs || !strings.Contains(stdout, "A fala de outras pessoas") {
		t.Fatalf("expected only audios on, and whose speech is kept, got %+v %q", world.writtenCfg.Sources, stdout)
	}
	world = initWorld("n\n\n\n\n")
	if _, stdout, _ := world.run("init"); world.writtenCfg.Sources.Audio || strings.Contains(stdout, "Transcrever os áudios") {
		t.Fatalf("expected no audio question without folders, got %q", stdout)
	}
}

func TestInitAsksAboutVideosOnlyWithImagesOrAudio(t *testing.T) {
	world := initWorld("n\n\n\n~/notas\n\ns\nn\nn\ns\n")
	if _, stdout, _ := world.run("init"); !world.writtenCfg.Sources.Video || !world.writtenCfg.Sources.Images || !strings.Contains(stdout, "Ler também os vídeos") {
		t.Fatalf("expected images and videos on, got %+v %q", world.writtenCfg.Sources, stdout)
	}
	world = initWorld("n\n\n\n~/notas\n\nn\nn\nn\ns\n")
	if _, stdout, _ := world.run("init"); world.writtenCfg.Sources.Video || strings.Contains(stdout, "Ler também os vídeos") {
		t.Fatalf("expected no video question without images and audio, got %q", stdout)
	}
}

func TestInitAsksAboutFacesOnlyWithImagesAndSaysWhatTheyAre(t *testing.T) {
	world := initWorld("n\n\n\n~/fotos\n\ns\nn\nn\nn\ns\n")
	if _, stdout, _ := world.run("init"); !world.writtenCfg.Sources.Faces || world.writtenCfg.Sources.Video || !strings.Contains(stdout, "dados biométricos") {
		t.Fatalf("expected faces on after the warning, got %+v %q", world.writtenCfg.Sources, stdout)
	}
	world = initWorld("n\n\n\n~/fotos\n\nn\nn\nn\ns\ns\n")
	if _, stdout, _ := world.run("init"); world.writtenCfg.Sources.Faces || strings.Contains(stdout, "dados biométricos") {
		t.Fatalf("expected no face question without images, got %q", stdout)
	}
	world = initWorld("n\n\n\n~/fotos\n\ns\n")
	if world.run("init"); world.writtenCfg.Sources.Faces {
		t.Fatal("expected faces off when the question is not answered")
	}
}
