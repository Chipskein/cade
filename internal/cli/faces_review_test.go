package cli

import (
	"strings"
	"testing"
)

const secondPartyPath = "/home/ana/fotos/festa2.png"

// reviewWorld has Ana's portrait named, and the party photos where a face is
// 80% like hers.
func reviewWorld(t *testing.T) *fakeWorld {
	t.Helper()
	world := facesWorld(t, true)
	addImage(t, world, secondPartyPath, 4)
	world.faceFinder.ByShade[4] = world.faceFinder.ByShade[2][:1]
	for _, args := range [][]string{{"ingest", "file"}, {"faces", "name", "Ana", portraitPath}} {
		if code, _, stderr := world.run(args...); code != 0 {
			t.Fatalf("%v: code %d: %s", args, code, stderr)
		}
	}
	return world
}

func TestReviewConfirmsAndRejects(t *testing.T) {
	world := reviewWorld(t)
	world.stdin = "talvez\ns\nn\n"
	code, stdout, stderr := world.run("faces", "review")
	if code != 0 || !strings.Contains(stdout, "É Ana? (80% parecido)") || !strings.Contains(stdout, "não entendida") || !strings.Contains(stdout, "1 confirmado, 1 rejeitado, 0 pulados") {
		t.Fatalf("code %d: %q %q", code, stdout, stderr)
	}
	world.stdin = "s\n"
	if _, stdout, _ := world.run("faces", "review", "ana"); strings.Contains(stdout, "É Ana?") {
		t.Errorf("the rejected face came back: %q", stdout)
	}
}

func TestReviewSkipsOnlyForNow(t *testing.T) {
	world := reviewWorld(t)
	world.stdin = "p\np\ns\n"
	if _, stdout, _ := world.run("faces", "review"); !strings.Contains(stdout, "0 confirmados, 0 rejeitados, 2 pulados") {
		t.Fatalf("review = %q", stdout)
	}
	world.stdin = "\n"
	if _, stdout, _ := world.run("faces", "review"); strings.Count(stdout, "É Ana?") != 1 || !strings.Contains(stdout, "nenhuma sugestão respondida") {
		t.Errorf("the next review = %q, expected the skipped ones back and Enter to stop", stdout)
	}
}

func TestReviewNeverNamesAFaceByItself(t *testing.T) {
	world := reviewWorld(t)
	world.run("faces", "review")
	for _, path := range []string{partyPath, secondPartyPath} {
		if got := facesOf(t, world, path)[0].Person; got != "" {
			t.Errorf("%s was named %q without an answer", path, got)
		}
	}
}

func TestReviewNeedsANamedFace(t *testing.T) {
	world := searchedWorld(t)
	if code, _, stderr := world.run("faces", "review"); code == 0 || !strings.Contains(stderr, "cade faces name") {
		t.Errorf("code %d: %q", code, stderr)
	}
	if code, _, stderr := reviewWorld(t).run("faces", "review", "Bia"); code == 0 || !strings.Contains(stderr, `"Bia"`) {
		t.Errorf("code %d: %q", code, stderr)
	}
}

func TestReviewShowsThePhotoOnATerminal(t *testing.T) {
	world := reviewWorld(t)
	world.preview = func(path string) string { return "<" + path + ">" }
	if _, stdout, _ := world.run("faces", "review"); !strings.Contains(stdout, "<"+storedFile(t, world, partyPath).File().Path+">") {
		t.Errorf("review = %q", stdout)
	}
}

func TestFacesForgetDeletesEverythingButThePhotos(t *testing.T) {
	world := reviewWorld(t)
	if code, _, _ := world.run("faces", "forget"); code == 0 || len(world.store.Faces.Scans) == 0 {
		t.Fatal("expected a refusal outside a terminal without --yes")
	}
	code, stdout, stderr := world.run("faces", "forget", "--yes")
	if code != 0 || !strings.Contains(stdout, "4 rostos apagados.") || !strings.Contains(stdout, "procura de novo") {
		t.Fatalf("code %d: %q %q", code, stdout, stderr)
	}
	if len(world.store.Faces.Scans) != 0 || len(world.store.Events) != 4 {
		t.Errorf("%d scans, %d events", len(world.store.Faces.Scans), len(world.store.Events))
	}
}
