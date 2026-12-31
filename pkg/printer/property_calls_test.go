package printer_test

import (
	"regexp"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

// TestPropertyRoundTrip exercises both serializers. Moving an expression
// changes caught exception positions, but must preserve its message and
// every other byte of the trace.
func TestPropertyRoundTrip(t *testing.T) {
	position := regexp.MustCompile(` \[line: [0-9]+, column: [0-9]+\]`)
	printProgram := func(source string) (string, error) {
		p := parser.New(lexer.New(source))
		program := p.ParseProgram()
		// Only the compiler can confirm that [] belongs to a property.
		// The execution check below compiles the printed program.
		for _, err := range p.Errors() {
			if err.DeferredIndex == nil || !err.DeferredIndex.Empty {
				return "", err
			}
		}
		return printer.New(printer.DefaultOptions()).Print(program), nil
	}
	for _, tc := range append(equivalence.PropertyCases(), equivalence.PropertyCompounds()...) {
		t.Run(tc.Name, func(t *testing.T) {
			for _, style := range []struct {
				format func(string) (string, error)
				name   string
			}{
				{printProgram, "printer"},
				{func(src string) (string, error) { return printer.FormatSource(src, printer.DetailedOptions()) }, "detailed"},
				{func(src string) (string, error) { return printer.FormatSource(src, printer.UpstreamOptions()) }, "upstream"},
			} {
				t.Run(style.name, func(t *testing.T) {
					rendered, err := style.format(tc.Source)
					if err != nil {
						t.Fatalf("first pass: %v", err)
					}
					again, err := style.format(rendered)
					if err != nil || again != rendered {
						t.Fatalf("second pass: %v\nfirst:\n%s\nsecond:\n%s", err, rendered, again)
					}
					engine, err := dwscript.New(dwscript.WithOutput(nil))
					if err != nil {
						t.Fatal(err)
					}
					result, err := engine.Eval(rendered)
					if err != nil {
						t.Fatalf("execution: %v\n%s", err, rendered)
					}
					if !result.Success || position.ReplaceAllString(result.Output, "") != position.ReplaceAllString(tc.Output, "") {
						t.Fatalf("output %q, want %q\n%s", result.Output, tc.Output, rendered)
					}
				})
			}
		})
	}
}

func TestFormatPropertyEmptyGroups(t *testing.T) {
	const prefix = `type T=class
 function Get(a: Integer; tag: Integer=4): Integer; begin Result:=a+tag; end;
 property P[i: Integer]: Integer index 7 read Get reintroduce;
 end;
 var obj:=new T; var a: array of Integer;
 `
	for _, profile := range []printer.Options{printer.DetailedOptions(), printer.UpstreamOptions()} {
		for _, tc := range []struct {
			stmt  string
			valid bool
		}{
			{"Print(obj.P[]);", true},
			{"Print(obj.P()[]);", true},
			{"Print(a[]);", false},
			{"Print(obj.P[]); Print(a[]);", false},
			{"Print(obj.P[1;);", false},
			{"Print(obj.P[]); {$error 'stop'}", false},
		} {
			t.Run(profile.Style.String()+"/"+tc.stmt, func(t *testing.T) {
				rendered, err := printer.FormatSource(prefix+tc.stmt, profile)
				if (err == nil) != tc.valid || !tc.valid && rendered != "" {
					t.Fatalf("FormatSource returned %q, %v", rendered, err)
				}
			})
		}
	}
}
