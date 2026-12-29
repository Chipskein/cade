package rag

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/queryplan"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testfakes"
)

// namedPhoto is a store with a beach photo whose only face is Ana's, by the
// user's word alone.
func namedPhoto(t *testing.T) *testfakes.FakeEventStore {
	t.Helper()
	ctx, store := context.Background(), graphStore()
	store.Events = append(store.Events, imageFile("beach", "uma pessoa numa praia"))
	store.Embeddings["beach"] = []float32{1, 0}
	if err := store.SaveFaces(ctx, "beach", "m", []face.Face{testfakes.FaceToward(0.123456)}); err != nil {
		t.Fatal(err)
	}
	if err := store.JudgeFace(ctx, store.Faces.Scans["beach"][0].ID, "Ana Prado", storage.FaceConfirmed); err != nil {
		t.Fatal(err)
	}
	return store
}

func photosOfAna() queryplan.Query {
	return queryplan.Query{Question: "em que fotos a Ana aparece?", Modality: entity.TypeImage, Entities: []string{"Ana"}}
}

func TestRetrieveFindsAPhotoByTheConfirmedPerson(t *testing.T) {
	hits, err := restrictedAnswerer(namedPhoto(t), &testfakes.FakeGenerator{}).Retrieve(context.Background(), photosOfAna(), AnswerObserver{})
	if err != nil || len(hits) != 1 || hits[0].Event.UID != "beach" || !slices.Equal(hits[0].Appearing, []string{"Ana Prado"}) {
		t.Fatalf("hits = %+v, %v", hits, err)
	}
}

func TestThePromptSaysWhoAppearsAndHoldsNoVector(t *testing.T) {
	generator := &testfakes.FakeGenerator{Reply: "Na praia [1]."}
	if _, err := restrictedAnswerer(namedPhoto(t), generator).Answer(context.Background(), photosOfAna(), AnswerObserver{}); err != nil {
		t.Fatal(err)
	}
	var prompt strings.Builder
	for _, message := range generator.LastMessages {
		prompt.WriteString(message.Content)
	}
	if !strings.Contains(prompt.String(), "quem aparece: Ana Prado") || strings.Contains(prompt.String(), "0.12345") {
		t.Errorf("prompt = %q", prompt.String())
	}
}

func TestAppearingNoteInEachLanguage(t *testing.T) {
	hit := storage.ScoredEvent{Event: event.Event{Source: event.SourceFile}, Appearing: []string{"Ana", "João"}}
	for wording, want := range map[*NoteWording]string{&PromptWording: "quem aparece: Ana, João", &EnglishWording: "who appears: Ana, João"} {
		if got := EvidenceNote(hit, time.UTC, *wording); got != want {
			t.Errorf("note = %q, expected %q", got, want)
		}
	}
}

func TestRelatedThingsLeaveOutPhotos(t *testing.T) {
	reached := []storage.ReachedEntity{
		{Entity: storage.Entity{ID: 1, Type: entity.TypeFile}}, {Entity: storage.Entity{ID: 2, Type: entity.TypeImage}}, {Entity: storage.Entity{ID: 3, Type: entity.TypePerson}}}
	if got := idsOfThings(reached); !slices.Equal(got, []int64{1}) {
		t.Errorf("things = %v, expected only the file", got)
	}
}
