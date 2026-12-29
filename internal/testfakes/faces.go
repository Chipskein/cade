package testfakes

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.FaceIndex = (*FakeEventStore)(nil)

// FakeFaces are the faces a FakeEventStore keeps, by image, and who they
// were rejected for, by face id and name key.
type FakeFaces struct {
	Scans    map[string][]storage.StoredFace
	Rejected map[int64][]string
	kept     int64
}

// ImagesWithoutFaceScan lists the present image files not searched.
func (f *FakeEventStore) ImagesWithoutFaceScan(context.Context) ([]storage.ImageFile, error) {
	var images []storage.ImageFile
	seen := map[string]bool{}
	for _, ev := range f.Events {
		hash, file := ev.Image().SHA256, ev.File()
		_, searched := f.Faces.Scans[hash]
		if ev.Source == event.SourceFile && hash != "" && !searched && !seen[hash] && file.RemovedAt.IsZero() {
			seen[hash] = true
			images = append(images, storage.ImageFile{SHA256: hash, Path: file.Path})
		}
	}
	return images, f.FailWith
}

// SaveFaces keeps faces while some event still shows the image.
func (f *FakeEventStore) SaveFaces(_ context.Context, sha256, _ string, faces []face.Face) error {
	path, shown := f.pathOfImage(sha256)
	if !shown || f.FailWith != nil {
		return f.FailWith
	}
	if f.Faces.Scans == nil {
		f.Faces.Scans = map[string][]storage.StoredFace{}
	}
	f.Faces.Scans[sha256] = []storage.StoredFace{}
	for i, found := range faces {
		f.Faces.kept++
		f.Faces.Scans[sha256] = append(f.Faces.Scans[sha256], storage.StoredFace{ID: f.Faces.kept, Image: storage.ImageFile{SHA256: sha256, Path: path}, Number: i + 1, Face: found})
	}
	return nil
}

func (f *FakeEventStore) pathOfImage(sha256 string) (string, bool) {
	if sha256 == "" {
		return "", false
	}
	index := slices.IndexFunc(f.Events, func(ev event.Event) bool { return ev.Image().SHA256 == sha256 })
	if index < 0 {
		return "", false
	}
	return f.Events[index].File().Path, true
}

// FacesOfImage lists the faces of the image.
func (f *FakeEventStore) FacesOfImage(_ context.Context, sha256 string) ([]storage.StoredFace, bool, error) {
	faces, searched := f.Faces.Scans[sha256]
	return slices.Clone(faces), searched, f.FailWith
}

func (f *FakeEventStore) allFaces() []storage.StoredFace {
	var all []storage.StoredFace
	for _, faces := range f.Faces.Scans {
		all = append(all, faces...)
	}
	slices.SortFunc(all, func(a, b storage.StoredFace) int { return cmp.Compare(a.ID, b.ID) })
	return all
}

// SimilarFaces ranks the other faces by similarity.
func (f *FakeEventStore) SimilarFaces(_ context.Context, faceID int64, limit int) ([]storage.SimilarFace, error) {
	all := f.allFaces()
	index := slices.IndexFunc(all, func(stored storage.StoredFace) bool { return stored.ID == faceID })
	if index < 0 {
		return nil, f.FailWith
	}
	var similar []storage.SimilarFace
	for _, other := range all {
		if other.ID != faceID {
			similar = append(similar, storage.SimilarFace{StoredFace: other, Similarity: face.Similarity(all[index].Vector, other.Vector)})
		}
	}
	slices.SortStableFunc(similar, func(a, b storage.SimilarFace) int { return cmp.Compare(b.Similarity, a.Similarity) })
	return similar[:min(limit, len(similar))], f.FailWith
}

// SuggestFaces compares the unnamed faces with the confirmed ones.
func (f *FakeEventStore) SuggestFaces(_ context.Context, personKey string, minSimilarity float64) ([]storage.FaceSuggestion, error) {
	var suggestions []storage.FaceSuggestion
	for _, unnamed := range f.allFaces() {
		if unnamed.Person != "" {
			continue
		}
		for name, similarity := range f.closestPeople(unnamed) {
			key := listing.NameKey(name)
			if similarity >= minSimilarity && (personKey == "" || personKey == key) && !slices.Contains(f.Faces.Rejected[unnamed.ID], key) {
				suggestions = append(suggestions, storage.FaceSuggestion{SimilarFace: storage.SimilarFace{StoredFace: unnamed, Similarity: similarity}, PersonKey: key, PersonName: name})
			}
		}
	}
	slices.SortStableFunc(suggestions, func(a, b storage.FaceSuggestion) int { return cmp.Compare(b.Similarity, a.Similarity) })
	return suggestions, f.FailWith
}

func (f *FakeEventStore) closestPeople(unnamed storage.StoredFace) map[string]float64 {
	closest := map[string]float64{}
	for _, known := range f.allFaces() {
		if known.Person != "" {
			closest[known.Person] = max(closest[known.Person], face.Similarity(unnamed.Vector, known.Vector))
		}
	}
	return closest
}

// JudgeFace names the face or remembers the rejection.
func (f *FakeEventStore) JudgeFace(_ context.Context, faceID int64, name string, verdict storage.FaceVerdict) error {
	for _, faces := range f.Faces.Scans {
		for i := range faces {
			if faces[i].ID != faceID {
				continue
			}
			if verdict == storage.FaceConfirmed {
				faces[i].Person = name
				return f.FailWith
			}
			if f.Faces.Rejected == nil {
				f.Faces.Rejected = map[int64][]string{}
			}
			f.Faces.Rejected[faceID] = append(f.Faces.Rejected[faceID], listing.NameKey(name))
			return f.FailWith
		}
	}
	return fmt.Errorf("face id %d is not stored", faceID)
}

// PeopleWithFaces lists the name keys of the named faces name matches.
func (f *FakeEventStore) PeopleWithFaces(_ context.Context, name string) ([]string, error) {
	var keys []string
	for _, stored := range f.allFaces() {
		if key := listing.NameKey(stored.Person); key != "" && strings.Contains(" "+key+" ", " "+listing.NameKey(name)+" ") {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys), f.FailWith
}

// EventsShowingPerson lists the events of the images with the person's face.
func (f *FakeEventStore) EventsShowingPerson(_ context.Context, personKey string) ([]event.Event, error) {
	var showing []event.Event
	for _, ev := range f.Events {
		if slices.ContainsFunc(f.appearing(ev), func(link storage.EntityLink) bool { return link.Key == personKey }) {
			showing = append(showing, ev)
		}
	}
	return showing, f.FailWith
}

// ForgetFacesOf deletes the person's faces, keeping the images searched.
func (f *FakeEventStore) ForgetFacesOf(_ context.Context, personKey string) (int, error) {
	removed := 0
	for hash, faces := range f.Faces.Scans {
		kept := slices.DeleteFunc(slices.Clone(faces), func(stored storage.StoredFace) bool { return listing.NameKey(stored.Person) == personKey })
		removed += len(faces) - len(kept)
		f.Faces.Scans[hash] = kept
	}
	return removed, f.FailWith
}

// ForgetAllFaces empties the index.
func (f *FakeEventStore) ForgetAllFaces(context.Context) (int, error) {
	removed := len(f.allFaces())
	f.Faces = FakeFaces{}
	return removed, f.FailWith
}

// FaceCounts sums up the faces kept.
func (f *FakeEventStore) FaceCounts(context.Context) (storage.FaceCounts, error) {
	counts := storage.FaceCounts{Images: len(f.Faces.Scans)}
	people := map[string]bool{}
	for _, stored := range f.allFaces() {
		counts.Faces++
		if stored.Person != "" {
			counts.Named++
			people[stored.Person] = true
		}
	}
	counts.People = len(people)
	return counts, f.FailWith
}

// appearing are the links of the people named in the image ev shows.
func (f *FakeEventStore) appearing(ev event.Event) []storage.EntityLink {
	var links []storage.EntityLink
	for _, stored := range f.Faces.Scans[ev.Image().SHA256] {
		if stored.Person != "" {
			ref := entity.Ref{Type: entity.TypePerson, Key: listing.NameKey(stored.Person)}
			person := f.storedEntity(ref)
			person.Name = stored.Person
			links = append(links, storage.EntityLink{Entity: person, Role: entity.RoleAppears})
		}
	}
	return links
}
