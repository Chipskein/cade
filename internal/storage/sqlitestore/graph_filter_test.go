package sqlitestore

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

// graphCorpus mixes what the graph filter must tell apart: images that
// name someone only in their description, a photo and a document attached
// to messages, a message citing a project, and commits on shared files.
func graphCorpus() []event.Event {
	image := func(uid, path, sha, description string) event.Event {
		metadata := event.File{Path: path}.Metadata()
		for key, value := range (event.Image{SHA256: sha, Status: event.CaptionDescribed, Description: description}).Metadata() {
			metadata[key] = value
		}
		return event.Event{UID: uid, Source: event.SourceFile, Timestamp: baseTime, Content: path + "\nImagem: " + description, Metadata: metadata}
	}
	attached := func(uid, attachment string) event.Event {
		message := event.Message{Sender: "Pedro Alves", Conversation: "Pedro Alves", Kind: event.KindOther}
		metadata := message.Metadata()
		metadata[event.AttachmentKey] = attachment
		return event.Event{UID: uid, Source: event.SourceWhatsApp, Timestamp: baseTime.Add(time.Hour), Content: message.Content(), Metadata: metadata}
	}
	commit := func(uid, author, file string) event.Event {
		return event.Event{UID: uid, Source: event.SourceGit, Timestamp: baseTime.Add(2 * time.Hour), Content: "commit " + uid + "\n" + file,
			Metadata: event.Commit{Repository: "/src/api", Author: author, Hash: uid, Files: []string{file}}.Metadata()}
	}
	cited := event.Message{Sender: "Carla Dias", Kind: event.KindChat, Text: "o João mandou o print do Orion"}
	return []event.Event{
		image("img-orion", "/prints/orion.png", "a1", "slide do projeto Orion apresentado por Joao Mendes"),
		image("img-receipt", "/whatsapp/IMG-1.png", "b2", "comprovante de transferência para João Mendes"),
		attached("wa-photo", "IMG-1.png"), attached("wa-doc", "contrato.pdf"),
		{UID: "teams-cited", Source: event.SourceTeams, Timestamp: baseTime, Content: cited.Content(), Metadata: cited.Metadata()},
		commit("git-rui", "Rui Costa", "erp/retry.go"), commit("git-carla", "Carla Dias", "erp/retry.go"),
		commit("git-cache", "Rui Costa", "catalog/cache.go"),
		image("img-beach", "/fotos/praia.png", "c3", "duas pessoas numa praia"),
	}
}

func storeWithGraphCorpus(t *testing.T) (*Store, []event.Event) {
	t.Helper()
	store, corpus := openTestStore(t), graphCorpus()
	for _, ev := range corpus {
		mustSave(t, store, ev, []float32{1, 0}) // a chunk, so the text is indexed
	}
	// The user says who is on the beach; no text does.
	testcheck.NoError(t, store.SaveFaces(context.Background(), "c3", "yunet+sface", []face.Face{faceAt(0), faceAt(50), faceAt(90)}))
	beach := facesOf(t, store, "c3")
	judge(t, store, beach[0].ID, "Zé", storage.FaceConfirmed)
	judge(t, store, beach[1].ID, "Thiago de Souza", storage.FaceConfirmed)
	judge(t, store, beach[2].ID, "Joana Lima", storage.FaceRejected)
	return store, corpus
}

// keptInMemory is the reference: GraphFilter.Keeps over the corpus, with
// each event's links as the store recorded them.
func keptInMemory(t *testing.T, store *Store, corpus []event.Event, graph storage.GraphFilter) []string {
	t.Helper()
	contents := map[string]string{}
	for _, ev := range corpus {
		contents[ev.UID] = ev.Content
	}
	var kept []string
	for _, ev := range corpus {
		if graph.Keeps(ev, graphLinks(t, store, ev.UID, contents)) {
			kept = append(kept, ev.UID)
		}
	}
	slices.Sort(kept)
	return kept
}

// graphLinks reads uid's entities and the contents of the other events
// showing its images.
func graphLinks(t *testing.T, store *Store, uid string, contents map[string]string) storage.GraphLinks {
	t.Helper()
	links, err := store.EntitiesOfEvent(context.Background(), uid)
	testcheck.NoError(t, err)
	var graph storage.GraphLinks
	for _, link := range links {
		graph.EntityIDs = append(graph.EntityIDs, link.ID)
		if link.Role == entity.RoleAppears {
			graph.PeopleKeys = append(graph.PeopleKeys, link.Key)
		}
		if link.Role == entity.RoleShows {
			graph.ShownTexts = append(graph.ShownTexts, showingContents(t, store, link.ID, contents)...)
		}
	}
	return graph
}

func showingContents(t *testing.T, store *Store, entityID int64, contents map[string]string) []string {
	t.Helper()
	uids, err := store.EventsOfEntity(context.Background(), entityID)
	testcheck.NoError(t, err)
	var texts []string
	for _, uid := range uids {
		texts = append(texts, contents[uid])
	}
	return texts
}

func keptInStore(t *testing.T, store *Store, graph storage.GraphFilter) []string {
	t.Helper()
	filter := storage.EventFilter{From: time.Unix(0, 0), To: baseTime.AddDate(1, 0, 0), Graph: graph}
	events, err := store.EventsMatching(context.Background(), filter)
	testcheck.NoError(t, err)
	kept := uidsOf(events)
	slices.Sort(kept)
	return kept
}

// retryFileID is the entity of erp/retry.go, which two commits changed.
func retryFileID(t *testing.T, store *Store) int64 {
	t.Helper()
	links, err := store.EntitiesOfEvent(context.Background(), "git-rui")
	testcheck.NoError(t, err)
	for _, link := range links {
		if link.Type == entity.TypeFile {
			return link.ID
		}
	}
	t.Fatal("expected git-rui to link its changed file")
	return 0
}

func TestEventsMatchingSelectsWhatTheGraphFilterKeeps(t *testing.T) {
	store, corpus := storeWithGraphCorpus(t)
	filters := map[string]storage.GraphFilter{
		"images":                    {Modality: entity.TypeImage},
		"João":                      {Appearing: []string{"João"}},
		"projeto do Orion":          {Appearing: []string{"projeto do Orion"}},
		"João in images":            {Modality: entity.TypeImage, Appearing: []string{"João"}},
		"João and Pedro":            {Appearing: []string{"João", "Pedro"}},
		"Pedro's images":            {Modality: entity.TypeImage, Appearing: []string{"Pedro", "transferência"}},
		"no words":                  {Appearing: []string{"Li"}},
		"a face, short name":        {Appearing: []string{"Zé"}},
		"a face, spelled otherwise": {Modality: entity.TypeImage, Appearing: []string{"Tiago Souza"}},
		"two faces":                 {Appearing: []string{"Zé", "Thiago"}},
		"a rejected face":           {Appearing: []string{"Joana"}},
		"retry file":                {EntityIDs: []int64{retryFileID(t, store)}},
	}
	for name, graph := range filters {
		want, got := keptInMemory(t, store, corpus, graph), keptInStore(t, store, graph)
		if !slices.Equal(got, want) {
			t.Errorf("%s: store kept %v, memory %v", name, got, want)
		}
	}
}

// The reference itself, so an agreeing pair cannot both be wrong.
func TestGraphFilterKeepsImagesAndTheNamesInThem(t *testing.T) {
	store, _ := storeWithGraphCorpus(t)
	cases := map[string][]string{
		"images":          keptInStore(t, store, storage.GraphFilter{Modality: entity.TypeImage}),
		"João in images":  keptInStore(t, store, storage.GraphFilter{Modality: entity.TypeImage, Appearing: []string{"João"}}),
		"Pedro's of João": keptInStore(t, store, storage.GraphFilter{Appearing: []string{"João", "Pedro"}}),
		"retry file":      keptInStore(t, store, storage.GraphFilter{EntityIDs: []int64{retryFileID(t, store)}}),
		"two faces":       keptInStore(t, store, storage.GraphFilter{Appearing: []string{"Zé", "Thiago"}}),
		"a rejected face": keptInStore(t, store, storage.GraphFilter{Appearing: []string{"Joana"}}),
	}
	want := map[string][]string{
		"two faces":      {"img-beach"},
		"images":         {"img-beach", "img-orion", "img-receipt", "wa-photo"},
		"João in images": {"img-orion", "img-receipt", "wa-photo"},
		// The file is the same picture Pedro sent, so it counts too.
		"Pedro's of João": {"img-receipt", "wa-photo"},
		"retry file":      {"git-carla", "git-rui"},
	}
	for name, got := range cases {
		if !slices.Equal(got, want[name]) {
			t.Errorf("%s: expected %v, got %v", name, want[name], got)
		}
	}
}

func TestResolveAppearingDropsNamesNobodyHas(t *testing.T) {
	store, _ := storeWithGraphCorpus(t)
	scope := storage.EventFilter{From: time.Unix(0, 0), To: baseTime.AddDate(1, 0, 0), Graph: storage.GraphFilter{Modality: entity.TypeImage}}
	filter, unknown, err := storage.ResolveAppearing(context.Background(), store, scope, []string{"João", "Beatriz", "Li"})
	testcheck.NoError(t, err)
	if !slices.Equal(filter.Graph.Appearing, []string{"João"}) || !slices.Equal(unknown, []string{"Beatriz", "Li"}) {
		t.Fatalf("expected João kept and Beatriz and Li unknown, got %v / %v", filter.Graph.Appearing, unknown)
	}
}
