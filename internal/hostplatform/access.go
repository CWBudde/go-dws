package hostplatform

import (
	"errors"
	"time"

	"github.com/cwbudde/go-dws/pkg/platform"
)

// Access is the executing engine's immutable selection of script services.
// Nil keeps the historical unrestricted behavior. A non-nil zero value denies
// all services here. Compiler inputs and the output writer are separate.
type Access struct {
	ReadFiles   bool
	WriteFiles  bool
	SharedState bool
	Clock       bool
	Sleep       bool
}

// CheckState guards global variables, queues and private variables, including
// the evaluator's lazy and writable-argument paths outside the registry.
func (a *Access) CheckState() error {
	if a != nil && !a.SharedState {
		return errors.New("shared state access denied")
	}
	return nil
}

// CheckClock also covers indirect reads used to determine expiration.
func (a *Access) CheckClock() error {
	if a != nil && !a.Clock {
		return errors.New("clock access denied")
	}
	return nil
}

// ReadClock applies the same check to compiler macros and runtime services.
func (a *Access) ReadClock(host platform.Platform) (time.Time, error) {
	if err := a.CheckClock(); err != nil {
		return time.Time{}, err
	}
	return host.Now(), nil
}

// Delay checks a positive sleep independently of clock access.
func (a *Access) Delay(host platform.Platform, d time.Duration) error {
	if a != nil && !a.Sleep {
		return errors.New("sleep access denied")
	}
	host.Sleep(d)
	return nil
}
