package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/tasks"
)

func taskKeys(t *testing.T, stdout string) []string {
	t.Helper()
	var reports []taskReport
	if err := json.Unmarshal([]byte(stdout), &reports); err != nil {
		t.Fatalf("expected a JSON array on stdout, got %v:\n%s", err, stdout)
	}
	var keys []string
	for _, report := range reports {
		keys = append(keys, report.Key)
	}
	slices.Sort(keys)
	return keys
}

func TestListedTasksLeavesOutOthersWithoutAll(t *testing.T) {
	all := []tasks.Task{{Key: "a", Involvement: tasks.Mine}, {Key: "b", Involvement: tasks.MentionedByOthers}, {Key: "c", Involvement: tasks.Consulted}}
	if listed := listedTasks(all, false); len(listed) != 2 || listed[0].Key != "a" || listed[1].Key != "c" {
		t.Fatalf("expected the user's and consulted tasks, got %+v", listed)
	}
	if listed := listedTasks(all, true); len(listed) != 3 {
		t.Fatalf("expected every task with --all, got %+v", listed)
	}
}

func TestTasksJSONFollowsAll(t *testing.T) {
	world := newFakeWorld()
	useProj4meTaskPattern(world)
	yesterday := time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)
	world.store.Events = []event.Event{
		teamsLink(yesterday, "vou pegar https://app.proj4.me/projects/14/tasks/162", true),
		teamsLink(yesterday.Add(time.Hour), "@Ana segue https://app.proj4.me/projects/115/tasks/1420", false),
	}
	code, stdout, stderr := world.run("tasks", "--json", "ontem")
	if got := taskKeys(t, stdout); code != 0 || !slices.Equal(got, []string{"14/162"}) {
		t.Fatalf("expected only the user's task, got %d %q (%s)", code, got, stderr)
	}
	if _, all, _ := world.run("tasks", "ontem", "--json", "--all"); !slices.Equal(taskKeys(t, all), []string{"115/1420", "14/162"}) {
		t.Fatalf("expected --all to include the others' task, got %s", all)
	}
}

func TestTasksJSONWithoutTasksIsAnEmptyArray(t *testing.T) {
	code, stdout, _ := newFakeWorld().run("tasks", "--json", "2026-01-01")
	if code != 0 || strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("expected [], got %d %q", code, stdout)
	}
}
