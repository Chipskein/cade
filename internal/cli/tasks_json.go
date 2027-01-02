package cli

import "github.com/chipskein/cade/internal/tasks"

// listedTasks are the tasks the text report lists: without --all, those
// that only appeared in other people's messages are left out.
//
//	taskReports(listedTasks(report.Tasks, false))
func listedTasks(all []tasks.Task, showAll bool) []tasks.Task {
	if showAll {
		return all
	}
	var listed []tasks.Task
	for _, task := range all {
		if task.Involvement != tasks.MentionedByOthers {
			listed = append(listed, task)
		}
	}
	return listed
}
