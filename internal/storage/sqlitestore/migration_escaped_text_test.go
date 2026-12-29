package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/privacy"
	"github.com/chipskein/cade/internal/testcheck"
)

// escapedByTheOldRule is ev as privacy.Event left it before version 20.
func escapedByTheOldRule(ev event.Event) event.Event {
	metadata := event.Metadata{}
	for key, value := range ev.Metadata {
		metadata[key] = privacy.Text(privacy.URL(value))
	}
	ev.Metadata = metadata
	return ev
}

func migrateFromVersion19(t *testing.T, store *Store) {
	t.Helper()
	_, err := store.db.Exec(`PRAGMA user_version = 19`)
	testcheck.NoError(t, err)
	testcheck.NoError(t, migrate(context.Background(), store.db, filepath.Join(t.TempDir(), "cade.db"), schemaMigrations, Hooks{}))
}

func describedFile(path, hash, description, visibleText string) event.Event {
	ev := imageFileEvent(path, hash, event.CaptionDescribed, visibleText)
	image := ev.Image()
	image.Description = description
	ev.Metadata = mergeMetadata(ev.Metadata, image.Metadata())
	ev.Content = filepath.Base(path) + "\n" + image.SearchableText()
	return ev
}

func assertDescribed(t *testing.T, store *Store, hash, description, visibleText string) {
	t.Helper()
	image, found, err := store.DescribedImage(context.Background(), hash)
	if err != nil || !found || image.Description != description || image.VisibleText != visibleText {
		t.Errorf("image %q = %+v, found = %v, err = %v; want %q and %q", hash, image, found, err, description, visibleText)
	}
}

func TestEscapedImageTextsAreRestoredFromTheEventText(t *testing.T) {
	store := openTestStore(t)
	const description, visible = "Um chat: alguém diz bom dia? sim", "Quanto custou? 50% do preço"
	mustSave(t, store, escapedByTheOldRule(describedFile("/prints/a.png", "h1", "Bom dia? "+visible, visible)), nil)
	page := event.PDFPageImage{Number: 1, Image: event.Image{SHA256: "p1", Status: event.CaptionDescribed, Description: "Página: é isso? sim", VisibleText: visible, Model: "qwen"}}
	scan := scannedPDF("/docs/scan.pdf", page)
	scan.Content = "scan.pdf\ntexto\f" + page.Image.SearchableText()
	mustSave(t, store, escapedByTheOldRule(scan), nil)
	mustSave(t, store, escapedByTheOldRule(describedFile("/prints/c.png", "h3", description, "")), nil)
	migrateFromVersion19(t, store)
	assertDescribed(t, store, "h1", "Bom dia? "+visible, visible)
	assertDescribed(t, store, "p1", "Página: é isso? sim", visible)
	assertDescribed(t, store, "h3", description, "")
}

func TestRestoringKeepsWhatItCannotProveAndMasksAddresses(t *testing.T) {
	store := openTestStore(t)
	forgottenText := describedFile("/prints/a.png", "h1", "Bom%20dia? sim", "")
	mustSave(t, store, forgottenText, nil)
	mustSave(t, store, escapedByTheOldRule(describedFile("/prints/b.png", "h2", "Abra example.com/cb?token=abc agora", "")), nil)
	migrateFromVersion19(t, store)
	assertDescribed(t, store, "h1", "Bom%20dia? sim", "")
	assertDescribed(t, store, "h2", "Abra example.com/cb agora", "")
}

func TestEscapedFilePathIsRestoredWhenTheUIDProvesIt(t *testing.T) {
	store := openTestStore(t)
	const path = "/notas/O que é? resumo.png"
	ev := escapedByTheOldRule(imageFileEvent(path, "h1", event.CaptionDescribed, ""))
	if ev.File().Path == path {
		t.Fatalf("expected the old rule to escape %q", path)
	}
	mustSave(t, store, ev, nil)
	migrateFromVersion19(t, store)
	removed, err := store.MarkMissingFiles(context.Background(), "/notas", map[string]bool{path: true}, baseTime)
	if err != nil || removed != 0 {
		t.Fatalf("expected the file still present, got %d removed (err %v)", removed, err)
	}
	stored, _, err := store.StoredEvent(context.Background(), ev.UID)
	testcheck.NoError(t, err)
	history, err := store.FileModificationsBetween(context.Background(), baseTime, baseTime.AddDate(0, 0, 1))
	if err != nil || stored.File().Path != path || len(history) != 1 || history[0].Path != path {
		t.Fatalf("path = %q, history = %+v (err %v), want %q", stored.File().Path, history, err, path)
	}
	assertDescribed(t, store, "h1", "um terminal", "")
}

func TestEscapedTitlesAndMessageTextsAreRestored(t *testing.T) {
	store := openTestStore(t)
	const title, text = "O que é Go? 50% mais - Busca", "Você viu? example.com/cb?token=abc agora"
	const address = "https://example.com/busca?q=go"
	visit := event.Event{UID: "v1", Source: event.SourceBrowser, Timestamp: baseTime, Content: title + "\n" + address,
		Metadata: event.Visit{Browser: "firefox", URL: address, Title: title}.Metadata()}
	mustSave(t, store, escapedByTheOldRule(visit), nil)
	message := event.Message{Sender: "Ana Souza", Kind: event.KindChat, Text: text}
	for uid, source := range map[string]event.Source{"m1": event.SourceTeams, "m2": event.SourceWhatsApp} {
		mustSave(t, store, escapedByTheOldRule(event.Event{UID: uid, Source: source, Timestamp: baseTime, Content: message.Content(), Metadata: message.Metadata()}), nil)
	}
	unproven := event.Event{UID: "v2", Source: event.SourceBrowser, Timestamp: baseTime, Content: "outro\n" + address,
		Metadata: event.Visit{URL: address, Title: "O%20que? sim"}.Metadata()}
	mustSave(t, store, unproven, nil)
	migrateFromVersion19(t, store)
	want := map[string]string{"v1": title, "v2": "O%20que? sim", "m1": "Você viu? example.com/cb agora", "m2": "Você viu? example.com/cb agora"}
	for uid, original := range want {
		stored, _, err := store.StoredEvent(context.Background(), uid)
		if got := stored.Visit().Title + stored.Message().Text; err != nil || got != original {
			t.Errorf("%s = %q (err %v), want %q", uid, got, err, original)
		}
	}
}
