package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/testfakes"
)

func TestForgetPersonDeletesTheirFacesAndKeepsThePhotos(t *testing.T) {
	world := reviewWorld(t)
	code, stdout, stderr := world.run("forget", "--person", "Ana", "--yes")
	if code != 0 || !strings.Contains(stdout, "rosto em") || !strings.Contains(stdout, "1 rosto apagado.") {
		t.Fatalf("code %d: %q %q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "2 rostos parecidos estão sem nome") {
		t.Errorf("expected a warning about the faces that stay: %q", stdout)
	}
	if len(world.store.Events) != 4 || len(facesOf(t, world, portraitPath)) != 0 {
		t.Errorf("%d events, faces %+v", len(world.store.Events), facesOf(t, world, portraitPath))
	}
	world.run("ingest", "file")
	if faces := facesOf(t, world, portraitPath); len(faces) != 0 {
		t.Errorf("the forgotten face came back: %+v", faces)
	}
}

func TestForgetPersonDeletesFacesAndEventsTogether(t *testing.T) {
	world := reviewWorld(t)
	knowsJoao(world)
	world.run("faces", "name", "João Silva", partyPath+"#1")
	if code, stdout, _ := world.run("forget", "--person", "João", "--yes"); code != 0 || !strings.Contains(stdout, "1 rosto apagado.") || !strings.Contains(stdout, "1 evento removido.") {
		t.Fatalf("code %d: %q", code, stdout)
	}
	if faces := facesOf(t, world, partyPath); len(faces) != 1 || len(world.store.Events) != 4 {
		t.Errorf("faces %+v, %d events", faces, len(world.store.Events))
	}
}

func TestForgetPersonAsksBeforeDeletingFaces(t *testing.T) {
	world := reviewWorld(t)
	world.interactive, world.stdin = true, "n\n"
	if code, _, stderr := world.run("forget", "--person", "Ana"); code != 0 || !strings.Contains(stderr, "As fotos ficam") || len(facesOf(t, world, portraitPath)) != 1 {
		t.Errorf("code %d: %q", code, stderr)
	}
}

func TestExportPersonIncludesThePhotosTheyAppearIn(t *testing.T) {
	world := reviewWorld(t)
	code, stdout, stderr := world.run("export", "--person", "Ana")
	uids := exportedUIDs(t, stdout)
	if code != 0 || !slices.Equal(uids, []string{storedFile(t, world, portraitPath).UID}) || !strings.Contains(stdout, `"person":"Ana"`) {
		t.Errorf("code %d: %v %q", code, uids, stderr)
	}
}

func TestPersonRecordCountsAnEventOnce(t *testing.T) {
	events := testfakes.PersonCorpus()
	record := personRecord{events: events[:2], photos: events[1:3]}
	if got := len(record.all()); got != 3 {
		t.Errorf("%d events, expected 3", got)
	}
}
