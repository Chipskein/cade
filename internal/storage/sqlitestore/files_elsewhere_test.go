package sqlitestore

import (
	"context"
	"maps"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

var notebook = event.Computer{ID: "9f2c", Name: "notebook"}

// elsewhere is file as `cade sync` stores it when it is on the notebook.
func elsewhere(file event.Event) event.Event {
	there := file.OnComputer(notebook)
	there.UID = event.ElsewhereUID(notebook.ID, file.UID)
	return there
}

func fileWith(path string, metadata event.Metadata) event.Event {
	file := fileVersionEvent(path, "texto", fileDay)
	maps.Copy(file.Metadata, metadata)
	return file
}

func TestIngestNeverFindsAFileOfAnotherComputerMissing(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	here := fileVersionEvent("/notas/a.md", "daqui", fileDay)
	mustSave(t, store, here, nil)
	mustSave(t, store, elsewhere(fileVersionEvent("/notas/a.md", "de lá", fileDay)), nil)
	removed, err := store.MarkMissingFiles(ctx, "/notas", nil, fileDay)
	there, _, _ := store.StoredEvent(ctx, event.ElsewhereUID(notebook.ID, here.UID))
	if err != nil || removed != 1 || !there.File().RemovedAt.IsZero() {
		t.Fatalf("expected only this computer's file missing, got %d and %+v (err %v)", removed, there.File(), err)
	}
}

// Describing or transcribing again opens the file, which is not here.
func TestFilesOfAnotherComputerAreNotReadAgain(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	image := event.Image{SHA256: "ab", Status: event.CaptionDescribed, Description: "um gato", Model: "antigo"}
	audio := event.Audio{SHA256: "cd", Status: event.AudioTranscribed, Transcript: "oi", Model: "antigo"}
	mustSave(t, store, elsewhere(fileWith("/fotos/a.png", image.Metadata())), nil)
	mustSave(t, store, elsewhere(fileWith("/audios/a.ogg", audio.Metadata())), nil)
	images, err := store.OutdatedImages(ctx, "novo", 1)
	testcheck.NoError(t, err)
	audios, err := store.OutdatedAudios(ctx, "novo", 1)
	testcheck.NoError(t, err)
	unscanned, err := store.ImagesWithoutFaceScan(ctx)
	testcheck.NoError(t, err)
	if len(images)+len(audios)+len(unscanned) != 0 {
		t.Fatalf("expected nothing to open, got %v, %v and %v", images, audios, unscanned)
	}
	if known, found, err := store.DescribedImage(ctx, "ab"); err != nil || !found || known.Description != "um gato" {
		t.Fatalf("expected the description reused for a copy found here, got %+v (err %v)", known, err)
	}
}

func TestVideosOfAnotherComputerAreNotReadAgain(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	frame := event.VideoFrame{Image: event.Image{SHA256: "ef", Status: event.CaptionDescribed, Description: "uma tela", Model: "antigo"}}
	video := event.Video{SHA256: "gh", Status: event.VideoRead, Frames: []event.VideoFrame{frame}}
	here := fileWith("/videos/a.mp4", video.Metadata())
	mustSave(t, store, elsewhere(here), nil)
	if outdated, err := store.OutdatedVideos(ctx, "novo", 1); err != nil || len(outdated) != 0 {
		t.Fatalf("expected nothing to open, got %+v (err %v)", outdated, err)
	}
	mustSave(t, store, here, nil)
	if outdated, err := store.OutdatedVideos(ctx, "novo", 1); err != nil || len(outdated) != 1 || outdated[0].UID != here.UID {
		t.Fatalf("expected this computer's copy, got %+v (err %v)", outdated, err)
	}
}
