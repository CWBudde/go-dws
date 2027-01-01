package dwscript

import (
	"errors"
	"fmt"
	"slices"
	"unicode"

	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Capabilities lists the host services a script may use. The zero value
// grants none. Select output separately with [WithOutput]. Some operations
// use multiple services, such as a shared variable with an expiration time.
type Capabilities struct {
	// SourceRoots grants read-only host directories for source dependencies
	// at compilation. Directories also serve as the default unit search path.
	// Nonempty roots are unsupported on js/wasm.
	SourceRoots []string
	// HostCalls lists registered Go functions and bound methods by their
	// case-insensitive registration names. It does not register them.
	HostCalls []string
	// HostUnits permits the named in-memory units, including dependency
	// units. Register their implementations separately with [Engine.RegisterUnit].
	HostUnits []string
	// ReadFiles and WriteFiles grant operations on the running platform's
	// entire filesystem. SourceRoots does not restrict these paths.
	ReadFiles  bool
	WriteFiles bool
	// SharedState grants global variables, queues and unit-private variables.
	// Each run starts empty. Use [ShareGlobalVars] to share globals and queues.
	SharedState bool
	// Clock grants the current time, including compiler time macros, expiration,
	// implicit date defaults and Randomize.
	Clock bool
	// Sleep grants delays independently of Clock.
	Sleep bool
}

// WithCapabilities selects an explicit host policy. Omitting this option
// preserves the engine defaults. Supply it once, in any order relative to
// [WithPlatform]. [New] copies the lists when applying the option.
//
// The compiling engine controls dependencies and time macros. [Engine.Run]
// applies its own policy even to programs compiled by another engine.
// These checks govern engine services. They cannot constrain arbitrary Go
// implementations, page JavaScript or the resources a script consumes.
func WithCapabilities(c Capabilities) Option {
	return func(opts *Options) error {
		if opts.Capabilities != nil {
			return errors.New("WithCapabilities may only be specified once")
		}
		snapshot := c
		opts.Capabilities = &snapshot
		return nil
	}
}

// Validate the final configuration regardless of option order. Retain no
// caller-owned slices, even when a custom Option supplied the policy.
func (e *Engine) configureCapabilities() error {
	opts := &e.options
	if opts.Capabilities == nil {
		return nil
	}
	policy := *opts.Capabilities
	calls := make(map[string]bool, len(policy.HostCalls))
	for _, name := range policy.HostCalls {
		if !validHostName(name) {
			return fmt.Errorf("invalid host call name %q", name)
		}
		key := ident.Normalize(name)
		if calls[key] {
			return fmt.Errorf("duplicate host call name %q", name)
		}
		calls[key] = true
	}
	units := make(map[string]bool, len(policy.HostUnits))
	for _, name := range policy.HostUnits {
		if !validUnitName(name) {
			return fmt.Errorf("invalid host unit name %q", name)
		}
		key := ident.Normalize(name)
		if units[key] {
			return fmt.Errorf("duplicate host unit name %q", name)
		}
		units[key] = true
	}
	roots, err := sourcefs.New(policy.SourceRoots)
	if err != nil {
		return err
	}
	paths, err := roots.UnitPaths(opts.UnitSearchPaths)
	if err != nil {
		return err
	}
	policy.HostCalls = slices.Clone(policy.HostCalls)
	policy.HostUnits = slices.Clone(policy.HostUnits)
	policy.SourceRoots = roots.Paths()
	opts.Capabilities = &policy
	opts.UnitSearchPaths = paths
	e.sources = roots
	e.access = &hostplatform.Access{
		HostCalls:   calls,
		HostUnits:   units,
		ReadFiles:   policy.ReadFiles,
		WriteFiles:  policy.WriteFiles,
		SharedState: policy.SharedState,
		Clock:       policy.Clock,
		Sleep:       policy.Sleep,
	}
	return nil
}

func validHostName(name string) bool {
	for i, ch := range name {
		if ch != '_' && !unicode.IsLetter(ch) && (i == 0 || ch < '0' || ch > '9') {
			return false
		}
	}
	return name != ""
}
