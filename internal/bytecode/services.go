package bytecode

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/contracts"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// services implements only the value-oriented registry context. In particular
// it does not implement VarParamContext, which can evaluate AST expressions.
// Reference arguments and lazy operations have explicit SSA instructions.
type services struct {
	builtins.ValueServices
	host      platform.Platform
	output    io.Writer
	writerErr error
	failure   *runtime.ErrorValue
	globals   *builtins.GlobalVarStore
	random    *runtime.XorShift
}

var _ builtins.Context = (*machine)(nil)

func newServices(opts Options) services {
	host := opts.Platform
	if host == nil {
		host = contracts.DefaultPlatform()
	}
	return services{host: host, output: opts.Output, random: runtime.NewXorShift()}
}

func (s *services) NewError(format string, args ...any) runtime.Value {
	return &runtime.ErrorValue{Message: fmt.Sprintf(format, args...)}
}
func (s *services) CurrentNode() ast.Node         { return nil }
func (s *services) CurrentUnit() string           { return "" }
func (s *services) FS() platform.FileSystem       { return s.host.FS() }
func (s *services) Now() time.Time                { return s.host.Now() }
func (s *services) Sleep(d time.Duration)         { s.host.Sleep(d) }
func (s *services) RandSource() *runtime.XorShift { return s.random }
func (m *machine) DateTimeFormatSettings() *builtins.DateTimeFormatSettings {
	current := m.store.Calendar()
	return &builtins.DateTimeFormatSettings{
		ShortDateFormat: current.ShortDate, LongDateFormat: current.LongDate,
		ShortTimeFormat: current.ShortTime, LongTimeFormat: current.LongTime,
		TimeAMString: current.AM, TimePMString: current.PM, Zone: builtins.TimeZone(current.Zone),
	}
}

func (s *services) GlobalVars() *builtins.GlobalVarStore {
	if s.globals == nil {
		if host, ok := s.host.(interface {
			GlobalVars() *builtins.GlobalVarStore
		}); ok {
			s.globals = host.GlobalVars()
		}
		if s.globals == nil {
			s.globals = builtins.NewGlobalVarStore()
			s.globals.SetClock(s.host.Now)
		}
	}
	return s.globals
}

func (s *services) WriteLine(text string) runtime.Value { return s.Write(text + "\n") }
func (s *services) Write(text string) runtime.Value {
	if s.output == nil || s.writerErr != nil {
		return nil
	}
	n, err := io.WriteString(s.output, text)
	if err == nil && n != len(text) {
		err = io.ErrShortWrite
	}
	if err != nil {
		s.writerErr = err
		return s.NewError("output write failed: %v", err)
	}
	return nil
}

func (s *services) GetTypeOf(v runtime.Value) string {
	if t := runtime.LanguageType(v); t != nil {
		return t.String()
	}
	if v == nil {
		return "Null"
	}
	return v.Type()
}
func (s *services) GetClassOf(v runtime.Value) string {
	if object, ok := v.(interface{ ClassName() string }); ok {
		return object.ClassName()
	}
	return ""
}

func (s *services) IsAssigned(v runtime.Value) bool {
	v = s.UnwrapVariant(v)
	switch v.(type) {
	case nil, *runtime.NilValue, *runtime.UnassignedValue:
		return false
	}
	return true
}

func (s *services) ConcatStrings(args []runtime.Value) runtime.Value {
	var result strings.Builder
	for i, arg := range args {
		text, ok := arg.(*runtime.StringValue)
		if !ok {
			return s.NewError("Concat() expects string as argument %d, got %s", i+1, s.GetTypeOf(arg))
		}
		result.WriteString(text.Value)
	}
	return &runtime.StringValue{Value: result.String()}
}

func (s *services) RaiseAssertionFailed(message string) {
	s.failure = &runtime.ErrorValue{Message: "Assertion failed: " + message}
}
