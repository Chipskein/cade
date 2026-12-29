package config

import (
	"fmt"
	"time"
)

// DaemonConfig sets up `cade daemon`, which keeps both models loaded for the
// next `ask` (#109). Nothing starts it but the user.
type DaemonConfig struct {
	// IdleMinutes ends the daemon after this long without an ask, freeing
	// its memory; 0 keeps it until `cade daemon stop`.
	IdleMinutes int `json:"idle_minutes"`
}

// defaultDaemonIdleMinutes spans the pause between two questions of one
// sitting, without holding ~2 GB of GPU memory for the rest of the day.
const defaultDaemonIdleMinutes = 10

// IdleLimit is IdleMinutes as a duration.
func (d DaemonConfig) IdleLimit() time.Duration {
	return time.Duration(d.IdleMinutes) * time.Minute
}

func (d DaemonConfig) validate() error {
	if d.IdleMinutes < 0 {
		return fmt.Errorf("daemon.idle_minutes is %d, expected 0 (never ends by itself) or more", d.IdleMinutes)
	}
	return nil
}
