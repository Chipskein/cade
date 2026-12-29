package queryplan

import (
	"testing"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/listing"
)

func directionPlan(direction listing.Direction, people ...string) Plan {
	return Plan{Criteria: listing.Criteria{Direction: direction, People: people}}
}

func TestGuardKeepsSupportedDirections(t *testing.T) {
	cases := map[string]Plan{
		"O que a Ana me passou ontem":           directionPlan(listing.Received, "Ana"),
		"mensagens que recebi da Ana":           directionPlan(listing.Received, "Ana"),
		"qual foi a última mensagem do Leandro": directionPlan(listing.Received, "Leandro"),
		"mensagens pro Willian hoje":            directionPlan(listing.Sent, "Willian"),
		"mensagens que mandei hoje":             directionPlan(listing.Sent),
	}
	for question, plan := range cases {
		direction := plan.Criteria.Direction
		if got := guardPlan(plan, question); got.Criteria.Direction != direction {
			t.Errorf("guardPlan(%q) dropped a supported direction", question)
		}
	}
}

// Regression: the model returned directions for "com X" questions.
func TestGuardDropsInventedDirections(t *testing.T) {
	cases := map[string]listing.Direction{
		"conversas com o Everton sobre a Norteagro": listing.Sent,
		"resumo do que conversei com a Ianne":       listing.Sent,
		"o Vitor falou algo sobre os PRs?":          listing.Received,
	}
	for question, direction := range cases {
		if got := guardPlan(directionPlan(direction), question); got.Criteria.Direction != listing.AnyDirection {
			t.Errorf("guardPlan(%q) kept an unsupported direction %v", question, direction)
		}
	}
}

// Regression: "essa semana" came back as "semana passada".
func TestGuardDropsPeriodNotInQuestion(t *testing.T) {
	plan := guardPlan(Plan{Period: "semana passada"}, "resumo do que conversei com a Ianne essa semana")
	kept := guardPlan(Plan{Period: "últimos 3 dias"}, "conversas nos ultimos 3 dias")
	if plan.Period != "" || kept.Period != "últimos 3 dias" {
		t.Fatalf("expected rewritten period dropped and literal one kept, got %q / %q", plan.Period, kept.Period)
	}
}

func TestGuardEnglishCues(t *testing.T) {
	kept := map[string]Plan{
		"what did Ana send me yesterday? she sent me a file": directionPlan(listing.Received, "Ana"),
		"messages from Ana today":                            directionPlan(listing.Received, "Ana"),
		"messages I sent to Rui":                             directionPlan(listing.Sent, "Rui"),
		"what did I tell the team":                           directionPlan(listing.Sent),
	}
	for question, plan := range kept {
		if got := guardPlan(plan, question); got.Criteria.Direction != plan.Criteria.Direction {
			t.Errorf("guardPlan(%q) dropped a supported direction", question)
		}
	}
	if got := guardPlan(directionPlan(listing.Received, "Everton"), "chats with Everton about the invoice"); got.Criteria.Direction != listing.AnyDirection {
		t.Error("\"with X\" must not keep a direction")
	}
}

func TestGuardTaskReport(t *testing.T) {
	cases := []struct {
		question string
		in       Plan
		mode     Mode
		status   TaskStatus
	}{
		{"quais tarefas finalizei essa semana?", Plan{Mode: ModeTasks, TaskStatus: OnlyDone}, ModeTasks, OnlyDone},
		{"quais tarefas estão com PR aberto?", Plan{Mode: ModeTasks, TaskStatus: OnlyDone}, ModeTasks, OnlyDone},
		{"which tasks are still in progress?", Plan{Mode: ModeTasks, TaskStatus: OnlyInProgress}, ModeTasks, OnlyInProgress},
		{"tarefas que não finalizei ontem", Plan{Mode: ModeTasks, TaskStatus: OnlyDone}, ModeTasks, AnyStatus},
		{"tarefas que não finalizei ontem", Plan{Mode: ModeTasks, TaskStatus: OnlyInProgress}, ModeTasks, OnlyInProgress},
		{"quais tarefas fiz ontem?", Plan{Mode: ModeTasks, TaskStatus: OnlyDone}, ModeTasks, AnyStatus},
		{"o que eu fiz ontem?", Plan{Mode: ModeTasks}, ModeAnswer, AnyStatus},
		{"mensagens que finalizei", Plan{Mode: ModeList, TaskStatus: OnlyDone}, ModeList, AnyStatus},
	}
	for _, c := range cases {
		got := guardPlan(c.in, c.question)
		if got.Mode != c.mode || got.TaskStatus != c.status {
			t.Errorf("guardPlan(%q): expected mode %d status %d, got %d %d", c.question, c.mode, c.status, got.Mode, got.TaskStatus)
		}
	}
}

func imagePlan(entities ...string) Plan {
	return Plan{Modality: entity.TypeImage, Entities: entities}
}

func TestGuardKeepsNamedEntitiesBesideImages(t *testing.T) {
	got := guardPlan(imagePlan("João Mendes", "projeto Orion"), "imagens do João sobre o projeto Orion?")
	if got.Modality != entity.TypeImage || len(got.Entities) != 2 {
		t.Fatalf("expected the image filter and both entities, got %+v", got)
	}
}

// A company in an ordinary question stays a topic: entities need images,
// images need a word for them, and an entity the question lacks is dropped.
func TestGuardDropsUnsupportedEntitiesAndModality(t *testing.T) {
	cases := map[string]Plan{
		"quais problemas tivemos com a Acme?": imagePlan("Acme"),
		"imagens do deploy":                   imagePlan("Zenite"),
	}
	cases["o que a Acme pediu?"] = Plan{Entities: []string{"Acme"}}
	for question, plan := range cases {
		got := guardPlan(plan, question)
		if len(got.Entities) != 0 {
			t.Errorf("guardPlan(%q) kept entities %v", question, got.Entities)
		}
	}
	if got := guardPlan(imagePlan(), "o que fiz ontem?"); got.Modality != "" {
		t.Errorf("expected no modality without a word for images, got %q", got.Modality)
	}
}

func TestGuardKeepsRelatedOnlyWithACueAndSomeoneNamed(t *testing.T) {
	seeded := Plan{Related: true, Criteria: listing.Criteria{People: []string{"Rui"}}}
	if !guardPlan(seeded, "quem mais mexeu no arquivo que o Rui alterou?").Related {
		t.Error("expected \"quem mais\" to keep the widening")
	}
	if guardPlan(seeded, "o que o Rui alterou?").Related {
		t.Error("expected no widening without a cue")
	}
	if guardPlan(Plan{Related: true}, "quem mais mexeu no deploy?").Related {
		t.Error("expected no widening without someone to start from")
	}
}

// Regression: "which recording talks about…" searched the browser history only.
func TestGuardDropsASourceWithoutAudios(t *testing.T) {
	cases := []struct {
		question   string
		have, want event.Source
	}{
		{"which recording talks about traffic?", event.SourceBrowser, ""},
		{"em qual áudio falam do deploy?", event.SourceGit, ""},
		{"em qual áudio falamos do deploy?", event.SourceTeams, ""},
		{"a gravação em que falamos do deploy", event.SourceFile, event.SourceFile},
		{"que páginas visitei sobre tráfego?", event.SourceBrowser, event.SourceBrowser},
	}
	for _, c := range cases {
		if got := guardPlan(Plan{Source: c.have}, c.question).Source; got != c.want {
			t.Errorf("guardPlan(%q) source = %q, want %q", c.question, got, c.want)
		}
	}
}

func TestGuardDropsASourceFromWhatIsInAVideo(t *testing.T) {
	cases := []struct {
		question   string
		have, want event.Source
	}{
		{"em qual vídeo aparece o gráfico de vendas?", event.SourceBrowser, ""},
		{"which video shows the sales chart?", event.SourceBrowser, ""},
		{"o vídeo em que falamos do orçamento", event.SourceTeams, ""},
		{"o vídeo em que falamos do orçamento", event.SourceFile, event.SourceFile},
		{"que vídeo que vi no YouTube fala de Kubernetes?", event.SourceBrowser, event.SourceBrowser},
		{"o vídeo que a Ana mandou no Teams mostrando o erro", event.SourceTeams, event.SourceTeams},
		{"que vídeos vi ontem?", event.SourceBrowser, event.SourceBrowser},
		{"que páginas falam de deploy?", event.SourceBrowser, event.SourceBrowser},
	}
	for _, c := range cases {
		if got := guardPlan(Plan{Source: c.have}, c.question).Source; got != c.want {
			t.Errorf("guardPlan(%q) source = %q, want %q", c.question, got, c.want)
		}
	}
}
