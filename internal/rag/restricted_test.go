package rag

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/queryplan"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/timeline"
)

func teamsMessage(uid, sender string, hour int) event.Event {
	return event.Event{UID: uid, Source: event.SourceTeams, Timestamp: time.Date(2026, 9, 25, hour, 0, 0, 0, time.UTC),
		Content: sender + ": " + uid, Metadata: event.Metadata{"sender": sender, "sent_by_me": "false", "conversation_kind": "chat"}}
}

// storeOfMessages holds Marcos's and Ana's messages; "near" vectors point
// at the query direction {1, 0}.
func storeOfMessages() *testfakes.FakeEventStore {
	store := testfakes.NewFakeEventStore()
	store.Events = []event.Event{
		teamsMessage("ana-near", "Ana Prado", 9), teamsMessage("marcos-far", "Marcos Lima", 10),
		teamsMessage("marcos-near", "Marcos Lima", 11), teamsMessage("marcos-old", "Marcos Lima", 8),
	}
	store.Events[3].Timestamp = store.Events[3].Timestamp.AddDate(0, 0, -30)
	store.Embeddings = map[string][]float32{
		"ana-near": {1, 0}, "marcos-far": {0, 1}, "marcos-near": {0.9, float32(math.Sqrt(1 - 0.81))}, "marcos-old": {1, 0},
	}
	return store
}

func restrictedAnswerer(store *testfakes.FakeEventStore, generator *testfakes.FakeGenerator) *Answerer {
	deps := Dependencies{Store: store, Embedder: &testfakes.FakeEmbedder{Vector: []float32{1, 0}}, Generator: generator,
		Now: func() time.Time { return fixedNow }, Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	return NewAnswerer(deps, Settings{TopK: 5, MaxDistance: 0.5, MaxAnswerTokens: 100})
}

// Regression: "o que o Marcos me pediu ontem?" mixed in other people's
// messages, because names cannot be enforced by vector similarity.
func TestAnswerWithPersonUsesOnlyTheirEvents(t *testing.T) {
	generator := &testfakes.FakeGenerator{Reply: "O Marcos pediu [1]."}
	days, _ := timeline.ParseDayRange("2026-09-25", "", fixedNow)
	var matched []string
	observer := AnswerObserver{PeopleResolved: func(m, _ []string) { matched = m }}
	question := queryplan.Query{Question: "o que o Marcos me pediu?", Days: &days, Criteria: listing.Criteria{People: []string{"Marcos"}}}
	answer, err := restrictedAnswerer(storeOfMessages(), generator).Answer(context.Background(), question, observer)
	if err != nil || len(answer.Evidence) != 2 || answer.Evidence[0].Event.UID != "marcos-near" || answer.Evidence[1].Event.UID != "marcos-far" {
		t.Fatalf("expected Marcos's two messages of the day, nearest first, got %+v (err %v)", answer.Evidence, err)
	}
	if len(matched) != 1 || matched[0] != "marcos" {
		t.Fatalf("expected marcos reported as matched, got %v", matched)
	}
}

// Regression: "Na pasta ~/Documents liste imagens" cited images from
// ~/Downloads, the nearest by meaning.
func TestRetrieveWithFolderUsesOnlyItsFiles(t *testing.T) {
	store := testfakes.NewFakeEventStore()
	for _, path := range []string{"/home/ana/Documents/a.png", "/home/ana/Downloads/b.png"} {
		store.Events = append(store.Events, event.Event{UID: path, Source: event.SourceFile, Timestamp: fixedNow.Add(-time.Hour),
			Content: path, Metadata: event.File{Path: path}.Metadata()})
	}
	store.Embeddings = map[string][]float32{"/home/ana/Documents/a.png": {0, 1}, "/home/ana/Downloads/b.png": {1, 0}}
	question := queryplan.Query{Question: "q", Source: event.SourceFile, Folder: "/home/ana/Documents"}
	hits, err := restrictedAnswerer(store, &testfakes.FakeGenerator{}).Retrieve(context.Background(), question, AnswerObserver{})
	if err != nil || len(hits) != 1 || hits[0].Event.UID != "/home/ana/Documents/a.png" {
		t.Fatalf("expected only the file under the folder, got %+v (err %v)", hits, err)
	}
}

func TestAnswerWithPersonHonoursTopK(t *testing.T) {
	answerer := restrictedAnswerer(storeOfMessages(), &testfakes.FakeGenerator{Reply: "x"})
	answerer.settings.TopK = 1
	question := queryplan.Query{Question: "q", Criteria: listing.Criteria{People: []string{"Marcos"}}}
	answer, _ := answerer.Answer(context.Background(), question, AnswerObserver{})
	if len(answer.Evidence) != 1 {
		t.Fatalf("expected top-1, got %d", len(answer.Evidence))
	}
}

func TestFilterByTopicKeepsCloseEventsChronologically(t *testing.T) {
	store := storeOfMessages()
	kept, err := restrictedAnswerer(store, &testfakes.FakeGenerator{}).FilterByTopic(context.Background(), "redis", store.Events)
	if err != nil || len(kept) != 3 || kept[0].UID != "marcos-old" || kept[1].UID != "ana-near" || kept[2].UID != "marcos-near" {
		t.Fatalf("expected the three near events in time order, got %+v (err %v)", kept, err)
	}
}

func TestCosineDistance(t *testing.T) {
	if cosineDistance([]float32{1, 0}, []float32{1, 0}) != 0 || cosineDistance([]float32{1, 0}, []float32{0, 1}) != 1 {
		t.Fatal("expected 0 for identical and 1 for orthogonal unit vectors")
	}
}

// Above max_filtered_events the matches are not ranked one by one: the
// vector index is searched and its hits kept only if they match.
func TestAnswerWithManyMatchesSearchesTheVectorIndex(t *testing.T) {
	store := storeOfMessages()
	for _, ev := range store.Events {
		store.SearchResults = append(store.SearchResults, storage.ScoredEvent{Event: ev, Distance: 0.1})
	}
	answerer := restrictedAnswerer(store, &testfakes.FakeGenerator{Reply: "x"})
	answerer.settings.MaxFilteredEvents = 1
	question := queryplan.Query{Question: "q", Criteria: listing.Criteria{People: []string{"Marcos"}}}
	hits, err := answerer.Retrieve(context.Background(), question, AnswerObserver{})
	if err != nil || len(hits) != 3 || store.LastQuery.Among == nil {
		t.Fatalf("expected Marcos's three messages through a filtered vector search, got %+v (err %v)", hits, err)
	}
	for _, hit := range hits {
		if hit.Event.Message().Sender != "Marcos Lima" {
			t.Fatalf("expected only Marcos's messages, got %q", hit.Event.Message().Sender)
		}
	}
}

func TestRetrieveAmongReportsStoreFailure(t *testing.T) {
	store := storeOfMessages()
	store.FailWith = errors.New("disk I/O error")
	question := queryplan.Query{Question: "q", Criteria: listing.Criteria{People: []string{"Marcos"}}}
	if _, err := restrictedAnswerer(store, &testfakes.FakeGenerator{}).Retrieve(context.Background(), question, AnswerObserver{}); err == nil {
		t.Fatal("expected the store error")
	}
}

// Regression (#127): a filtered question ranked by meaning alone, so the
// screenshot saying "error:" stayed below the cut.
func TestRetrieveAmongFusesTheTopicsWords(t *testing.T) {
	cases := map[string]struct {
		topic string
		mode  Mode
		first string
	}{
		"topic":       {"erro", ModeHybrid, "marcos-far"},
		"no topic":    {"", ModeHybrid, "marcos-near"},
		"vector mode": {"erro", ModeVector, "marcos-near"},
	}
	days, _ := timeline.ParseDayRange("2026-09-25", "", fixedNow)
	for name, c := range cases {
		store := storeOfMessages()
		ana, far := store.Events[0], store.Events[1]
		store.LexicalResults = []storage.ScoredEvent{{Event: ana}, {Event: far}}
		answerer := restrictedAnswerer(store, &testfakes.FakeGenerator{})
		answerer.settings.Mode = c.mode
		query := queryplan.Query{Question: "que erro o Marcos mandou?", Topic: c.topic, Days: &days, Criteria: listing.Criteria{People: []string{"Marcos"}}}
		hits, err := answerer.Retrieve(context.Background(), query, AnswerObserver{})
		if err != nil || len(hits) != 2 || hits[0].Event.UID != c.first {
			t.Errorf("%s: expected Marcos's 2 messages, %s first, got %+v (err %v)", name, c.first, hits, err)
		}
	}
}

func TestInOrderOfKeepsOnlyRankedEvents(t *testing.T) {
	a, b, other := scored("a", event.SourceTeams, 0.1), scored("b", event.SourceTeams, 0.2), scored("x", event.SourceTeams, 0)
	unscored := storage.ScoredEvent{Event: b.Event}
	got := inOrderOf([]storage.ScoredEvent{other, unscored, a}, []storage.ScoredEvent{a, b})
	if len(got) != 2 || got[0].Event.UID != "b" || got[0].Distance != 0.2 || got[1].Event.UID != "a" {
		t.Fatalf("expected b then a with their distances, got %+v", got)
	}
}
