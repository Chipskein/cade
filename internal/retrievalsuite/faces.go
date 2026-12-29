package retrievalsuite

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
)

// suiteFaceModel marks faces no model found.
const suiteFaceModel = "retrieval-suite"

// namePeople stores one face per name of Appearing and confirms it, as the
// user does with `cade faces name` (#23). The search reads only who was
// confirmed, so the vectors need not come from a real face.
func namePeople(ctx context.Context, store storage.EventStore, corpusEvents []CorpusEvent) error {
	for _, corpusEvent := range corpusEvents {
		if len(corpusEvent.Appearing) == 0 {
			continue
		}
		index, supported := store.(storage.FaceIndex)
		if !supported {
			return fmt.Errorf("corpus event %q names people in a photo, expected a store that keeps faces, got %T", corpusEvent.ID, store)
		}
		if err := nameFaces(ctx, index, corpusEvent); err != nil {
			return fmt.Errorf("corpus event %q: %w", corpusEvent.ID, err)
		}
	}
	return nil
}

func nameFaces(ctx context.Context, index storage.FaceIndex, corpusEvent CorpusEvent) error {
	hash := event.Event{Metadata: corpusEvent.Metadata}.Image().SHA256
	_, searched, err := index.FacesOfImage(ctx, hash)
	if err != nil || searched {
		return err // a sweep runs the suite several times over one store
	}
	if err := index.SaveFaces(ctx, hash, suiteFaceModel, anyFaces(len(corpusEvent.Appearing))); err != nil {
		return err
	}
	stored, _, err := index.FacesOfImage(ctx, hash)
	if err != nil {
		return err
	}
	if len(stored) != len(corpusEvent.Appearing) {
		return fmt.Errorf("%d faces kept for image %q, expected %d: appearing needs metadata.%s", len(stored), hash, len(corpusEvent.Appearing), event.ImageSHA256Key)
	}
	for i, name := range corpusEvent.Appearing {
		if err := index.JudgeFace(ctx, stored[i].ID, name, storage.FaceConfirmed); err != nil {
			return err
		}
	}
	return nil
}

func anyFaces(count int) []face.Face {
	faces := make([]face.Face, count)
	for i := range faces {
		faces[i] = face.Face{Confidence: 1, Vector: make([]float32, face.VectorSize)}
		faces[i].Vector[i%face.VectorSize] = 1
	}
	return faces
}
