package dwscript

import (
	"errors"
	"strings"
	"testing"
)

type hostValueError struct{}

func (hostValueError) Error() string { return "struct failure" }

type hostPointerError struct{}

func (e *hostPointerError) Error() string {
	if e == nil {
		return "typed nil"
	}
	return "pointer failure"
}

type hostSliceError []string
type hostMapError map[string]string
type hostFuncError func()
type hostChanError chan int

func (hostSliceError) Error() string { return "slice failure" }
func (hostMapError) Error() string   { return "map failure" }
func (hostFuncError) Error() string  { return "func failure" }
func (hostChanError) Error() string  { return "chan failure" }

func TestCheckedEHostHandler(t *testing.T) {
	engine := typedHostEngine(t, map[string]any{
		"HostCall": func() error { return hostValueError{} },
	})
	result, err := engine.Eval(`
		try
			HostCall();
		except
			on E: EHost do PrintLn(E.ExceptionClass + ': ' + E.Message);
		end;

		try
			try
				raise Exception.Create('script failure');
			except
				on E: EHost do PrintLn('unexpected host exception');
			end;
		except
			on E: Exception do PrintLn(E.Message);
		end;
	`)
	if err != nil || !result.Success {
		t.Fatalf("Eval = %+v, %v", result, err)
	}
	const want = "dwscript.hostValueError: struct failure\nscript failure\n"
	if result.Output != want {
		t.Fatalf("output = %q, want %q", result.Output, want)
	}
}

func TestConcreteHostErrors(t *testing.T) {
	const proc = "HostCall(); PrintLn('ok');"
	const fn = "PrintLn(HostCall());"
	for _, tc := range []struct {
		host             any
		name, call, want string
	}{
		{func() hostValueError { return hostValueError{} }, "struct", proc, "struct failure"},
		{func() (int, hostValueError) { return 7, hostValueError{} }, "result and struct", fn, "struct failure"},
		{func() error { return errors.New("host failure") }, "interface", proc, "host failure"},
		{func() (int, error) { return 7, errors.New("host failure") }, "result and interface", fn, "host failure"},
		{func() error { return nil }, "nil interface", proc, "ok"},
		{func() (int, error) { return 7, nil }, "result and nil interface", fn, "7"},
		{func() *hostPointerError { return &hostPointerError{} }, "pointer", proc, "pointer failure"},
		{func() *hostPointerError { return nil }, "nil pointer", proc, "ok"},
		{func() (int, *hostPointerError) { return 7, nil }, "result and nil pointer", fn, "7"},
		{func() error { return (*hostPointerError)(nil) }, "interface holding nil pointer", proc, "typed nil"},
		{func() (int, error) { return 7, (*hostPointerError)(nil) }, "result and interface holding nil pointer", fn, "typed nil"},
		{func() hostSliceError { return nil }, "nil slice", proc, "ok"},
		{func() hostSliceError { return hostSliceError{} }, "empty slice", proc, "slice failure"},
		{func() hostMapError { return nil }, "nil map", proc, "ok"},
		{func() hostFuncError { return nil }, "nil func", proc, "ok"},
		{func() hostChanError { return nil }, "nil channel", proc, "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, handler := range []string{"Exception", "EHost"} {
				t.Run(handler, func(t *testing.T) {
					engine := typedHostEngine(t, map[string]any{"HostCall": tc.host})
					result, err := engine.Eval("try " + tc.call + " except on E: " + handler + " do PrintLn(E.Message); end;")
					if err != nil || !result.Success {
						t.Fatalf("Eval = %+v, %v", result, err)
					}
					if result.Output != tc.want+"\n" {
						t.Fatalf("output = %.150q, want %q", result.Output, tc.want+"\n")
					}
				})
			}
		})
	}
}

func TestConcreteHostPanic(t *testing.T) {
	engine := typedHostEngine(t, map[string]any{
		"HostCall": func() hostValueError { panic(hostValueError{}) },
	})
	result, err := engine.Eval("try HostCall(); except on E: EHost do PrintLn(E.Message); end;")
	if err != nil || !result.Success || !strings.HasPrefix(result.Output, "panic: struct failure\n") {
		t.Fatalf("Eval = %+v, %v", result, err)
	}
}
