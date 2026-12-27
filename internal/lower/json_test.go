package lower_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
)

func TestLower_JSONParseDrivers(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "fixtures")
	for _, name := range []string{"varisarray", "varisclear", "varisnumeric", "varisstr2"} {
		path := filepath.Join(root, "FunctionsVariant", name+".pas")
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			parse   string
			defines []string
		}{
			{"variant.nativeparse", nil},
			{"variant.jsonparse", []string{"JS_CODEGEN"}},
		} {
			t.Run(name+"/"+tc.parse, func(t *testing.T) {
				r := frontend.CompileWithOptions(strings.TrimPrefix(string(src), "\uFEFF"), frontend.Options{
					Filename: path, UnitSearchPaths: []string{filepath.Join(root, "BuildScripts")}, Defines: tc.defines,
				})
				if r.HasFatalDiagnostics() {
					t.Fatal(r.DiagnosticStrings())
				}
				checkJSONIntrinsics(t, verified(t, r), tc.parse)
			})
		}
	}
}

func checkJSONIntrinsics(t *testing.T, m *ir.Module, parse string) {
	t.Helper()
	for _, want := range []struct {
		name   string
		params []ir.Type
	}{
		{parse, []ir.Type{ir.String}},
		{"variant.index", []ir.Type{ir.Variant, ir.Int}},
		{"variant.index", []ir.Type{ir.Variant, ir.String}},
	} {
		found := slices.ContainsFunc(m.Functions, func(fn *ir.Function) bool {
			return fn.Builtin && fn.Name == want.name && fn.Return == ir.Variant &&
				slices.EqualFunc(fn.Params, want.params, func(value *ir.Value, typ ir.Type) bool { return value.Type == typ })
		})
		if !found {
			t.Errorf("missing %s%v returning Variant: %s", want.name, want.params, ir.Dump(m))
		}
	}
}

func TestLower_JSONParseShadow(t *testing.T) {
	const parser = `type TParser = class
 function Parse(s: String): Integer; begin Result := Length(s); end;
 end;`
	const host = `type THost = class
 fParser: TParser;
 %s
 procedure RunParser; begin PrintLn(json.Parse('test')); end;
 end;
 var host := new THost; host.fParser := new TParser; host.RunParser;`
	for _, tc := range []struct{ name, src string }{
		{"parameter", `procedure RunParser(JSON: TParser); begin PrintLn(json.Parse('test')); end;
 RunParser(new TParser);`},
		{"field", `type THost = class
 JSON: TParser;
 procedure RunParser; begin PrintLn(json.Parse('test')); end;
 end;
 var host := new THost; host.JSON := new TParser; host.RunParser;`},
		{"property", fmt.Sprintf(host, "property JSON: TParser read fParser;")},
		{"method", fmt.Sprintf(host, "function JSON: TParser; begin Result := fParser; end;")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checked(t, parser+tc.src)
			dump := ir.Dump(verified(t, r))
			if strings.Contains(dump, "variant.nativeparse") || strings.Contains(dump, "variant.jsonparse") {
				t.Fatalf("shadowed method lowered as intrinsic: %s", dump)
			}
			runUnitJS(t, r, "4\n", "")
		})
	}
}

func TestLower_JSONParseNested(t *testing.T) {
	const src = `var s := '{"Items":[123]}';
 var v := json.pArse(s);
 procedure Test(x: Variant); begin PrintLn(x) end;
 Test(v.Items[0]);`
	m := verified(t, checked(t, src))
	checkJSONIntrinsics(t, m, "variant.nativeparse")
	if dump := ir.Dump(m); !strings.Contains(dump, `"Items"`) {
		t.Errorf("missing native binding or case-sensitive field reference: %s", dump)
	}
}

func TestLower_JSONParseSignature(t *testing.T) {
	for _, src := range []string{"JSON.Parse();", "JSON.Parse(123);", "JSON.Parse('1', '2');", "JSON.ParseUTF8('1');"} {
		if m, err := lower.Lower(checked(t, src)); err == nil || m != nil {
			t.Errorf("unexpected support for %s", src)
		}
	}
}

func TestLower_JSONParseConnectorMethods(t *testing.T) {
	const prefix = `var v := JSON.Parse('{"Clone":"value"}');`
	if dump := ir.Dump(verified(t, checked(t, prefix+"PrintLn(v.Clone);"))); !strings.Contains(dump, "variant.index") {
		t.Errorf("missing field lookup for Clone: %s", dump)
	}
	for _, call := range []string{"v.Clone()", "v.High()", "v[0].TypeName()", "v.Length()", "v.Low()"} {
		t.Run(call, func(t *testing.T) {
			m, err := lower.Lower(checked(t, prefix+"PrintLn("+call+");"))
			var unsupported *lower.UnsupportedError
			if m != nil || !errors.As(err, &unsupported) || unsupported.Construct != "JSONVariant method" {
				t.Fatalf("want unsupported JSONVariant method, got %v, %v", m, err)
			}
		})
	}
}
