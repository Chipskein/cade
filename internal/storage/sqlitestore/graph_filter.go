package sqlitestore

import (
	"strings"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/imagefile"
	"github.com/chipskein/cade/internal/storage"
)

// A GraphFilter runs over the entity links and the text index, so it
// reads no content either. It must select what storage.GraphFilter.Keeps
// keeps in memory; graph_filter_test.go compares the two.

// addGraph narrows condition to graph's modality, names and entities.
func addGraph(condition *sqlCondition, graph storage.GraphFilter) {
	if graph.Modality != "" {
		addModality(condition, graph.Modality)
	}
	for _, name := range graph.Appearing {
		addAppearing(condition, name)
	}
	if len(graph.EntityIDs) > 0 {
		addLinkedEntities(condition, graph.EntityIDs)
	}
}

// addModality keeps events showing an entity of kind, or, for images,
// messages whose attachment has an image extension.
func addModality(condition *sqlCondition, kind entity.Type) {
	shows := `events.id IN (SELECT link.event_id FROM event_entities AS link JOIN entities ON entities.id = link.entity_id
		WHERE link.role = ` + literal(string(entity.RoleShows)) + ` AND entities.type = ?)`
	if kind != entity.TypeImage {
		condition.add(shows, string(kind))
		return
	}
	attachment := `lower(` + eventMetadataField(event.AttachmentKey) + `)`
	var extensions []string
	args := []any{string(kind)}
	for _, extension := range imagefile.DescribedExtensions {
		extensions = append(extensions, attachment+` LIKE ?`)
		args = append(args, "%"+string(extension))
	}
	condition.add(`(`+shows+` OR `+strings.Join(extensions, " OR ")+`)`, args...)
}

// addAppearing keeps events with a chunk holding every word of name, showing
// an image some such event shows, or one where the user confirmed a person so
// named. The subqueries do not depend on the outer row, so the text index is
// searched once. A name without words to look for keeps nothing, as in memory.
func addAppearing(condition *sqlCondition, name string) {
	var options []string
	var args []any
	if words := storage.AppearingWords(name); len(words) > 0 {
		match := `"` + strings.Join(words, `" AND "`) + `"`
		options = append(options, `(events.source, events.content_hash) IN (`+matchingTexts+`)`, `events.id IN (`+showingMatchingImage+`)`)
		args = append(args, match, match)
	}
	if words := storage.AppearingPersonWords(name); len(words) > 0 {
		options = append(options, `events.id IN (`+showingPerson+strings.Repeat(personHasWord, len(words))+`)`)
		for _, word := range words {
			args = append(args, " "+word+" ")
		}
	}
	if len(options) == 0 {
		condition.add(`0`)
		return
	}
	condition.add(`(`+strings.Join(options, ` OR `)+`)`, args...)
}

// showingPerson are the events where a person the user confirmed appears;
// personHasWord narrows them to those whose name has the bound word.
var showingPerson = `SELECT appearance.event_id FROM event_entities AS appearance JOIN entities AS person ON person.id = appearance.entity_id
	WHERE appearance.role = ` + appearsRole

const personHasWord = ` AND instr(' ' || person.entity_key || ' ', ?) > 0`

// matchingTexts are the texts with a chunk matching the bound FTS query.
const matchingTexts = `SELECT chunks.source, chunks.content_hash
	FROM chunks_fts JOIN chunks ON chunks.id = chunks_fts.rowid WHERE chunks_fts MATCH ?`

// showingMatchingImage are the events showing an image that an event
// with a matching text shows.
var showingMatchingImage = `SELECT shown.event_id FROM event_entities AS shown
	WHERE shown.role = ` + literal(string(entity.RoleShows)) + ` AND shown.entity_id IN (
		SELECT other.entity_id FROM event_entities AS other JOIN events AS described ON described.id = other.event_id
		WHERE other.role = ` + literal(string(entity.RoleShows)) + ` AND (described.source, described.content_hash) IN (` + matchingTexts + `))`

// addLinkedEntities keeps events linked to any of ids.
func addLinkedEntities(condition *sqlCondition, ids []int64) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	condition.add(`events.id IN (SELECT event_id FROM event_entities WHERE entity_id IN (`+placeholders(len(ids))+`))`, args...)
}
