package fixtureconfig

import (
	"path/filepath"
	"time"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// TimeZone is the IANA location used to score DWScript fixtures. The
// FunctionsTime suite expects CET and CEST offsets in incmonth and
// local_utc_unix. The encode and utc scripts reject a UTC host.
const TimeZone = "Europe/Berlin"

// UsesScriptClock selects the fixture whose first increments must all run
// before its 1 ms expiration, regardless of host scheduling or output delays.
func UsesScriptClock(category, path string) bool {
	return category == "FunctionsGlobalVars" && filepath.Base(path) == "inc_expire.pas"
}

// ScriptClock is a fixture platform whose time advances only through Sleep.
type ScriptClock struct {
	platform.Platform
	now     time.Time
	globals *builtins.GlobalVarStore
}

// NewScriptClock gives one fixture run an independent clock and global store.
func NewScriptClock() *ScriptClock {
	clock := &ScriptClock{
		Platform: hostplatform.Default(),
		now:      time.Date(2026, 9, 19, 0, 0, 0, 0, time.UTC),
		globals:  builtins.NewGlobalVarStore(),
	}
	clock.globals.SetClock(clock.Now)
	return clock
}

// Now returns the current script time.
func (c *ScriptClock) Now() time.Time { return c.now }

// Sleep advances script time without blocking the host.
func (c *ScriptClock) Sleep(duration time.Duration) {
	if duration > 0 {
		c.now = c.now.Add(duration)
	}
}

// GlobalVars returns this run's store with expiration tied to script time.
func (c *ScriptClock) GlobalVars() *builtins.GlobalVarStore { return c.globals }
