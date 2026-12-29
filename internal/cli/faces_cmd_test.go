package cli

import (
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// searchedWorld is facesWorld after `ingest file`.
func searchedWorld(t *testing.T) *fakeWorld {
	t.Helper()
	world := facesWorld(t, true)
	if code, _, stderr := world.run("ingest", "file"); code != 0 {
		t.Fatalf("ingest: code %d: %s", code, stderr)
	}
	return world
}

func facesOf(t *testing.T, world *fakeWorld, path string) []storage.StoredFace {
	t.Helper()
	return world.store.Faces.Scans[storedFile(t, world, path).Image().SHA256]
}

func TestFacesSummarizesWhatIsKept(t *testing.T) {
	world := searchedWorld(t)
	world.run("faces", "name", "Ana", portraitPath)
	addImage(t, world, "/home/ana/fotos/nova.png", 9)
	world.cfg.Sources.Faces = false
	world.run("ingest", "file")
	code, stdout, stderr := world.run("faces")
	if code != 0 || !strings.Contains(stdout, "3 fotos examinadas: 3 rostos, 1 com nome (1 pessoa)") || !strings.Contains(stdout, "1 foto ainda não examinada; `sources.faces` está desligado") {
		t.Errorf("code %d: %q %q", code, stdout, stderr)
	}
}

func TestFacesShowNumbersAndPlacesEachFace(t *testing.T) {
	world := searchedWorld(t)
	code, stdout, _ := world.run("faces", "show", partyPath)
	if code != 0 || !strings.Contains(stdout, "#1  no centro, no meio  confiança 90%") || !strings.Contains(stdout, "#2") {
		t.Errorf("party: %d %q", code, stdout)
	}
	if _, stdout, _ := world.run("faces", "show", beachPath); !strings.Contains(stdout, "nenhum rosto") {
		t.Errorf("beach: %q", stdout)
	}
}

func TestFacesShowOfAPhotoNotSearchedSaysHow(t *testing.T) {
	world := searchedWorld(t)
	addImage(t, world, "/home/ana/fotos/nova.png", 9)
	if code, _, stderr := world.run("faces", "show", "/home/ana/fotos/nova.png"); code == 0 || !strings.Contains(stderr, "rode `cade ingest file`") {
		t.Errorf("code %d: %q", code, stderr)
	}
	if code, _, stderr := world.run("faces", "show", "/home/ana/fotos/falta.png"); code == 0 || !strings.Contains(stderr, "falta.png") {
		t.Errorf("missing file: code %d: %q", code, stderr)
	}
}

func TestFacesNameOfAGroupNeedsTheNumber(t *testing.T) {
	world := searchedWorld(t)
	if code, _, stderr := world.run("faces", "name", "Ana", partyPath); code == 0 || !strings.Contains(stderr, "2 rostos") || !strings.Contains(stderr, "festa.png#1") {
		t.Fatalf("code %d: %q", code, stderr)
	}
	if code, _, stderr := world.run("faces", "name", "Ana", partyPath+"#3"); code == 0 || !strings.Contains(stderr, "não há rosto 3") {
		t.Fatalf("code %d: %q", code, stderr)
	}
	if code, stdout, stderr := world.run("faces", "name", "Ana", partyPath+"#2"); code != 0 || !strings.Contains(stdout, "Ana") {
		t.Fatalf("code %d: %q %q", code, stdout, stderr)
	}
	if faces := facesOf(t, world, partyPath); faces[0].Person != "" || faces[1].Person != "Ana" {
		t.Errorf("faces = %+v", faces)
	}
}

// knowsJoao adds a message João Silva sent, so the name is of someone known.
func knowsJoao(world *fakeWorld) {
	sent := event.Message{Sender: "João Silva", Text: "oi", Kind: event.KindChat}
	world.store.Events = append(world.store.Events, event.Event{UID: "joao-1", Source: event.SourceTeams, Timestamp: cliNow, Content: sent.Content(), Metadata: sent.Metadata()})
}

func TestFacesNameAsksWhetherItIsSomeoneKnown(t *testing.T) {
	for _, test := range []struct{ answer, want string }{{"s\n", "joao silva"}, {"n\n", "João"}} {
		world := searchedWorld(t)
		knowsJoao(world)
		world.interactive, world.stdin = true, test.answer
		if code, _, stderr := world.run("faces", "name", "João", portraitPath); code != 0 || !strings.Contains(stderr, "mesma pessoa?") {
			t.Fatalf("code %d: %q", code, stderr)
		}
		if got := facesOf(t, world, portraitPath)[0].Person; got != test.want {
			t.Errorf("answer %q: person = %q, expected %q", test.answer, got, test.want)
		}
	}
}

func TestFacesNameOutsideATerminalNeedsYes(t *testing.T) {
	world := searchedWorld(t)
	knowsJoao(world)
	if code, _, stderr := world.run("faces", "name", "João", portraitPath); code == 0 || !strings.Contains(stderr, "--yes") {
		t.Fatalf("code %d: %q", code, stderr)
	}
	if code, _, stderr := world.run("faces", "name", "João", portraitPath, "--yes"); code != 0 || facesOf(t, world, portraitPath)[0].Person != "joao silva" {
		t.Fatalf("code %d: %q", code, stderr)
	}
}

func TestFacesNameRefusesANameOfSeveralPeople(t *testing.T) {
	world := searchedWorld(t)
	knowsJoao(world)
	world.run("faces", "name", "João Prado", partyPath+"#2")
	if code, _, stderr := world.run("faces", "name", "João", portraitPath, "--yes"); code == 0 || !strings.Contains(stderr, "joao prado, joao silva") {
		t.Fatalf("code %d: %q", code, stderr)
	}
	if code, _, stderr := world.run("faces", "name", "?!", portraitPath); code == 0 || !strings.Contains(stderr, "sem letras") {
		t.Errorf("code %d: %q", code, stderr)
	}
}

func TestFacesSimilarListsTheClosestFirst(t *testing.T) {
	world := searchedWorld(t)
	world.run("faces", "name", "Bia", partyPath+"#2")
	code, stdout, stderr := world.run("faces", "similar", portraitPath)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if code != 0 || len(lines) != 2 || !strings.Contains(lines[0], "80%") || !strings.Contains(lines[0], "festa.png#1") || !strings.HasSuffix(lines[1], "Bia") {
		t.Errorf("code %d: %q %q", code, stdout, stderr)
	}
}

func TestFacesRefusesAnUnknownCommand(t *testing.T) {
	world := searchedWorld(t)
	if code, _, stderr := world.run("faces", "sumir"); code == 0 || !strings.Contains(stderr, `"sumir"`) {
		t.Errorf("code %d: %q", code, stderr)
	}
	if code, _, _ := world.run("faces", "show"); code == 0 {
		t.Error("show without a photo must fail")
	}
}

func TestPercentOfUnrelatedFacesIsZero(t *testing.T) {
	if percentOf(-0.4) != 0 || percentOf(0.8) != 80 {
		t.Errorf("percents = %v and %v", percentOf(-0.4), percentOf(0.8))
	}
}
