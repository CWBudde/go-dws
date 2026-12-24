package dwscript

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func runExceptionScript(t *testing.T, engine *Engine, source string) string {
	t.Helper()
	engine.SetOutput(nil)
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Run(program)
	if err != nil {
		t.Fatal(err)
	}
	return result.Output
}

func TestCountedLoopPendingException(t *testing.T) {
	for _, tc := range []struct{ name, loop string }{
		{"ascending", "1 to 3"},
		{"descending", "3 downto 1"},
		{"ascending step", "1 to 5 step 2"},
		{"descending step", "5 downto 1 step 2"},
		{"nested", "1 to 3 do for var j := 3 downto 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := fmt.Sprintf(`
				var hits := 0;
				try
					for var i := %s do begin
						Inc(hits);
						raise Exception.Create('stop');
					end;
				except
					on E: Exception do Print(hits);
				end;
			`, tc.loop)
			checked, err := New()
			if err != nil {
				t.Fatal(err)
			}
			if got := runExceptionScript(t, checked, source); got != "1" {
				t.Errorf("handler printed %q, want 1", got)
			}

			// Registered callbacks are resolved at runtime only.
			engine, err := New(WithTypeCheck(false))
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			if err := engine.RegisterFunction("TickHost", func() int64 {
				calls++
				return 1
			}); err != nil {
				t.Fatal(err)
			}
			got := runExceptionScript(t, engine, strings.Replace(source, "Inc(hits)", "hits += TickHost()", 1))
			if got != "1" || calls != 1 {
				t.Errorf("handler printed %q, host called %d times, want 1 each", got, calls)
			}
		})
	}
}

func TestExceptionClausePropagation(t *testing.T) {
	position := regexp.MustCompile(` \[line: [0-9]+, column: [0-9]+\]$`)
	for _, tc := range []struct{ name, body, want string }{
		{"finally", "try Print('start '); finally Print(1 div zero); end;", "start Division by zero"},
		{"typed handler", "try raise original; except on E: Exception do Print(1 div zero); end;", "Division by zero"},
		{"else", "try raise original; except on E: EOther do Print('wrong'); else Print(1 div zero); end;", "Division by zero"},
		{"cleanup failure replaces pending", "try raise original; finally Print(1 div zero); end;", "Division by zero"},
		{"cleanup raise replaces pending", "try raise original; finally raise Exception.Create('new'); end;", "new"},
		{"cleanup preserves pending", "try raise original; finally Print('clean '); end;", "clean same original"},
		{"routine sees pending exception", `
			try raise original; finally ShowCaught; end;
		`, "original same original"},
		{"else re-raise", `
			try
				raise EOther.Create('outer');
			except
				on E: EOther do begin
					try raise original;
					except
						on F: EOther do Print('wrong');
					else
						if ExceptObject = original then Print('inner ');
						raise;
					end;
				end;
			end;
		`, "inner same original"},
		{"nested re-raise", `
			try
				raise original;
			except
				on E: Exception do begin
					try raise EOther.Create('inner'); except on F: EOther do Print(F.Message); end;
					if ExceptObject = original then Print(' restored ');
					raise;
				end;
			end;
		`, "inner restored same original"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := New()
			if err != nil {
				t.Fatal(err)
			}
			got := runExceptionScript(t, engine, `
				type EOther = class(Exception) end;
				var zero := 0;
				var original := Exception.Create('original');
				procedure ShowCaught; begin Print(ExceptObject.Message); Print(' '); end;
				try
					`+tc.body+`
					Print('fell through');
				except
					on Caught: Exception do begin
						if Caught = original then Print('same ');
						Print(Caught.Message);
					end;
				end;
				if ExceptObject <> nil then Print('leaked');
			`)
			if position.ReplaceAllString(got, "") != tc.want {
				t.Errorf("output %q, want %q", got, tc.want)
			}
		})
	}
}
