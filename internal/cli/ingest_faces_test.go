package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/faceindex"
	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/testfakes"
)

func (w *fakeWorld) loadFaceFinder(config.FacesConfig) (faceindex.Finder, error) {
	w.faceFinderLoads++
	return w.faceFinder, nil
}

const (
	portraitPath = "/home/ana/fotos/retrato.png"
	partyPath    = "/home/ana/fotos/festa.png"
	beachPath    = "/home/ana/fotos/praia.png"
)

// facesWorld has a portrait, a party with the same person and another one, and
// a beach without anyone.
func facesWorld(t *testing.T, facesOn bool) *fakeWorld {
	t.Helper()
	world := newFakeWorld()
	world.realFiles = true
	world.cfg.Sources.Images, world.cfg.Sources.Faces = true, facesOn
	world.cfg.Sources.Directories = []string{"/home/ana/fotos"}
	world.describer = &testfakes.FakeImageDescriber{Reply: "Description: uma foto"}
	world.faceFinder = &testfakes.FakeFaceFinder{ByShade: map[uint8][]face.Face{
		1: {testfakes.FaceToward(1)}, 2: {testfakes.FaceToward(0.8), testfakes.FaceToward(-1)}}}
	addImage(t, world, portraitPath, 1)
	addImage(t, world, partyPath, 2)
	addImage(t, world, beachPath, 3)
	return world
}

func TestIngestFindsFacesWhenOn(t *testing.T) {
	world := facesWorld(t, true)
	code, stdout, stderr := world.run("ingest", "file")
	if code != 0 || world.faceFinderLoads != 1 {
		t.Fatalf("code %d, %d loads: %s", code, world.faceFinderLoads, stderr)
	}
	if !strings.Contains(stdout, "rostos   3 fotos examinadas, 3 rostos, 0 para depois, 0 ilegíveis") || !strings.Contains(stdout, "cade faces review") {
		t.Errorf("report = %q", stdout)
	}
	party := storedFile(t, world, partyPath)
	if faces := world.store.Faces.Scans[party.Image().SHA256]; len(faces) != 2 {
		t.Errorf("faces of the party = %+v", faces)
	}
	if world.runState.State.Stage != ingestrun.StageFindingFaces {
		t.Errorf("last stage = %+v", world.runState.State)
	}
	if _, stdout, _ := world.run("ingest", "file"); world.faceFinderLoads != 1 || strings.Contains(stdout, "rostos") {
		t.Errorf("the second run searched again (%d loads): %q", world.faceFinderLoads, stdout)
	}
}

func TestIngestKeepsNoFacesWhenOff(t *testing.T) {
	world := facesWorld(t, false)
	if code, _, stderr := world.run("ingest", "file"); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if world.faceFinderLoads != 0 || len(world.store.Faces.Scans) != 0 {
		t.Errorf("%d loads, scans %v: nothing biometric without sources.faces", world.faceFinderLoads, world.store.Faces.Scans)
	}
}

func TestIngestSearchesPhotosStoredBeforeFacesWereOn(t *testing.T) {
	world := facesWorld(t, false)
	world.run("ingest", "file")
	world.cfg.Sources.Faces, world.cfg.Ingest.MaxFaceImagesPerRun = true, 2
	if _, stdout, _ := world.run("ingest", "file"); !strings.Contains(stdout, "2 fotos examinadas") || !strings.Contains(stdout, "1 para depois") || !strings.Contains(stdout, "próximas execuções") {
		t.Errorf("first run = %q", stdout)
	}
	if _, stdout, _ := world.run("ingest", "file"); !strings.Contains(stdout, "1 foto examinada") {
		t.Errorf("second run = %q", stdout)
	}
}

func TestIngestOfAnotherSourceSearchesNoPhotos(t *testing.T) {
	world := facesWorld(t, false)
	world.run("ingest", "file")
	world.cfg.Sources.Faces = true
	if code, _, stderr := world.run("ingest", "git"); code != 0 || world.faceFinderLoads != 0 {
		t.Errorf("code %d, %d loads: %s", code, world.faceFinderLoads, stderr)
	}
}

func TestAFaceModelFailureKeepsTheFilesIngested(t *testing.T) {
	world := facesWorld(t, true)
	world.faceFinder.FailWith = errors.New("another network")
	code, _, stderr := world.run("ingest", "file")
	if code == 0 || !strings.Contains(stderr, "another network") || len(world.store.Events) != 3 {
		t.Errorf("code %d, %d events, stderr %q", code, len(world.store.Events), stderr)
	}
}

func TestGentleIngestRestsBetweenPhotos(t *testing.T) {
	world := facesWorld(t, false)
	world.run("ingest", "file")
	world.cfg.Sources.Faces = true
	world.pacingClock.Step, world.pacingClock.Slept = 1, nil
	if code, _, stderr := world.run("ingest", "--gentle", "file"); code != 0 || len(world.pacingClock.Slept) < 3 {
		t.Errorf("code %d, rests %v: %s", code, world.pacingClock.Slept, stderr)
	}
}
