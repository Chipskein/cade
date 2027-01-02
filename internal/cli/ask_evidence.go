package cli

import (
	"context"

	"github.com/chipskein/cade/internal/queryplan"
	"github.com/chipskein/cade/internal/rag"
	"github.com/chipskein/cade/internal/storage"
)

// evidenceForQuery is `ask --json --no-answer`: retrieval only, so the
// generator is never loaded here (#138).
func (env commandEnv) evidenceForQuery(ctx context.Context, models *askModels, query queryplan.Query, session *askSession) error {
	answerer, err := models.answerer(ctx)
	if err != nil {
		return err
	}
	session.status.show(session.stageMessage(rag.StageSearching))
	hits, err := answerer.Retrieve(ctx, query, session.observer())
	if err != nil {
		session.status.clear()
		return err
	}
	return session.writeReport(query, func(report *askReport) { report.Answer = evidenceOnlyReport(hits) })
}

// evidenceOnlyReport is an answer without text: the evidence with its
// excerpts, none cited.
//
//	report.Answer = evidenceOnlyReport(hits)
func evidenceOnlyReport(hits []storage.ScoredEvent) *answerReport {
	report := answerReportOf(rag.Answer{Found: len(hits) > 0, Evidence: hits})
	for i, entry := range report.Evidence {
		if !entry.Untrusted {
			part := storage.Chunk{Start: entry.ExcerptStart, End: entry.ExcerptEnd}
			report.Evidence[i].Excerpt = part.Text(hits[i].Event.Content)
		}
	}
	return report
}
