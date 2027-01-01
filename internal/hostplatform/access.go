package hostplatform

import (
	"errors"
	"fmt"
	"time"

	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// Access is the executing engine's immutable selection of script services.
// Nil keeps the historical unrestricted behavior. A non-nil zero value denies
// all services here. Compiler inputs and the output writer are separate.
type Access struct {
	// HostCalls uses the same normalized registration names as the registry.
	HostCalls   map[string]bool
	HostUnits   map[string]bool
	ReadFiles   bool
	WriteFiles  bool
	SharedState bool
	Clock       bool
	Sleep       bool
}

// CheckHostCall authorizes the registration, independently of its Go
// implementation, receiver or any name the script uses to reach it.
func (a *Access) CheckHostCall(name string) error {
	if a != nil && !a.HostCalls[ident.Normalize(name)] {
		return fmt.Errorf("host function %q access denied", name)
	}
	return nil
}

// CheckHostUnit authorizes one explicitly installed library, including
// its private implementations. It grants no standalone host functions.
func (a *Access) CheckHostUnit(name string) error {
	if a != nil && !a.HostUnits[ident.Normalize(name)] {
		return fmt.Errorf("host unit %q access denied", name)
	}
	return nil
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
