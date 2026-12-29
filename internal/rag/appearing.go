package rag

import (
	"context"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/storage"
)

// withAppearing tells each hit showing an image who the user confirmed in it
// (#23). No text names them, so without the note the model would answer that it
// does not know who is in the photo. It is read at each answer: forgetting a
// person takes their name from every one at once.
func (a *Answerer) withAppearing(ctx context.Context, hits []storage.ScoredEvent) ([]storage.ScoredEvent, error) {
	for i := range hits {
		if !storage.Holds(hits[i].Event, entity.TypeImage) {
			continue
		}
		links, err := a.store.EntitiesOfEvent(ctx, hits[i].Event.UID)
		if err != nil {
			return nil, err
		}
		hits[i].Appearing = namesAppearing(links)
	}
	return hits, nil
}

func namesAppearing(links []storage.EntityLink) []string {
	var names []string
	for _, link := range links {
		if link.Role == entity.RoleAppears {
			names = append(names, link.Name)
		}
	}
	return names
}
