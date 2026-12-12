package fixtureconfig

import (
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// The two classes in UMemoryTests.TestUnit delegate to per-run host callbacks.
// Parse their declarations separately to preserve fixture source positions.
const memoryUnit = `
procedure MemoryCreate(Obj: TObject); external;
procedure MemoryBoom(Obj: TObject); external;
procedure MemoryKeep(Obj: TObject); external;
procedure MemoryCleanup(Obj: TObject); external;

type
 TExposedClass = class
   constructor Create;
   procedure KeepExternalRef;
   destructor Destroy; override;
 end;
 TExposedBoomClass = class
   constructor Create;
 end;

constructor TExposedClass.Create;
begin MemoryCreate(Self); end;
procedure TExposedClass.KeepExternalRef;
begin MemoryKeep(Self); end;
destructor TExposedClass.Destroy;
begin MemoryCleanup(Self); end;
constructor TExposedBoomClass.Create;
begin MemoryBoom(Self); end;
`

// ParseMemory parses a Memory fixture with the declarations supplied by TestUnit.
func ParseMemory(source string, opts frontend.Options) *frontend.Result {
	parsed := frontend.ParseWithOptions(source, opts)
	host := frontend.Parse(memoryUnit)
	if host.HasFatalDiagnostics() {
		return host
	}
	if parsed.Program != nil {
		parsed.Program.Statements = append(host.Program.Statements, parsed.Program.Statements...)
	}
	return parsed
}

// MemoryHost owns the host references created during one fixture execution.
type MemoryHost struct {
	live map[*runtime.ObjectInstance]bool
	kept *runtime.ObjectInstance
}

// Bind installs the callbacks used by the Memory test unit.
func (h *MemoryHost) Bind(register func(string, func(*runtime.ObjectInstance) error) error) error {
	h.live = make(map[*runtime.ObjectInstance]bool)
	for name, fn := range map[string]func(*runtime.ObjectInstance) error{
		"MemoryCreate":  h.create,
		"MemoryBoom":    func(*runtime.ObjectInstance) error { return errors.New("boom") },
		"MemoryKeep":    h.keep,
		"MemoryCleanup": h.cleanup,
	} {
		if err := register(name, fn); err != nil {
			return err
		}
	}
	return nil
}

func (h *MemoryHost) create(obj *runtime.ObjectInstance) error {
	if h.live[obj] {
		return fmt.Errorf("duplicate external object for %s", obj.Class.GetName())
	}
	h.live[obj] = true
	return nil
}

func (h *MemoryHost) keep(obj *runtime.ObjectInstance) error {
	if !h.live[obj] {
		return errors.New("invalid external reference")
	}
	h.kept = obj
	return nil
}

func (h *MemoryHost) cleanup(obj *runtime.ObjectInstance) error {
	if !h.live[obj] {
		return errors.New("invalid external cleanup")
	}
	delete(h.live, obj)
	return nil
}

// Close releases remaining host objects, including cycles, at execution end.
// A script reference retained by KeepExternalRef survives host cleanup.
func (h *MemoryHost) Close() {
	clear(h.live)
}
