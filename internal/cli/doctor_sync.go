package cli

import (
	"fmt"

	"github.com/chipskein/cade/internal/doctor"
	"github.com/chipskein/cade/internal/storage"
)

// renderSyncs says how long ago each of the user's other computers synced
// (#124). One never seen again may have been given away, so age is not a
// problem by itself.
func (env commandEnv) renderSyncs(computers []storage.SyncedComputer) {
	for _, computer := range computers {
		summary := computer.Label() + ": " + env.lastSync(computer)
		if !computer.LastSyncAt.IsZero() {
			summary += fmt.Sprintf(env.language.pick(" (há %s)", " (%s ago)"), env.ingestAge(env.toolkit.Now().Sub(computer.LastSyncAt)))
		}
		fmt.Fprintf(env.stdout, "%-6s %-22s %s\n", severityLabel(doctor.SeverityOK, env.language), env.language.pick("sincronização", "sync"), summary)
	}
}
