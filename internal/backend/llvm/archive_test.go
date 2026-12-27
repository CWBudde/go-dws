package llvm

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"

	"github.com/llir/llvm/ir"
	"github.com/llir/llvm/ir/types"
)

// Every archive entry point must have the same scalar widths and parameter
// order on both sides. A mismatch can link and still corrupt native state.
func TestNativeABI(t *testing.T) {
	m := ir.NewModule()
	_ = declareRuntime(m)
	exports := bridgeSignatures(t)
	if len(m.Funcs) == 0 {
		t.Fatal("no runtime imports")
	}
	for _, fn := range m.Funcs {
		if got := exports[fn.Name()]; got != fn.Sig.String() {
			t.Errorf("%s: native %q, compiler %q", fn.Name(), got, fn.Sig)
		}
		delete(exports, fn.Name())
	}
	if len(exports) > 0 {
		t.Errorf("undeclared runtime exports: %v", exports)
	}
}

func bridgeSignatures(t *testing.T) map[string]string {
	t.Helper()
	exports := make(map[string]string)
	paths, err := fs.Glob(sources, "bridge/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		data, err := sources.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Doc == nil {
				continue
			}
			name := fn.Name.Name
			if !strings.Contains(fn.Doc.List[len(fn.Doc.List)-1].Text, "//export "+name) {
				continue
			}
			ret := types.Type(types.Void)
			if fn.Type.Results != nil {
				ret = abiType(t, fn.Type.Results.List[0].Type)
			}
			var args []types.Type
			for _, p := range fn.Type.Params.List {
				for range p.Names {
					args = append(args, abiType(t, p.Type))
				}
			}
			exports[name] = types.NewFunc(ret, args...).String()
		}
	}
	return exports
}

func abiType(t *testing.T, v ast.Expr) types.Type {
	t.Helper()
	switch x := v.(type) {
	case *ast.Ident:
		switch x.Name {
		case "uint32":
			return types.I32
		case "int64", "uint64":
			return types.I64
		}
	case *ast.StarExpr:
		return types.NewPointer(abiType(t, x.X))
	case *ast.SelectorExpr:
		if x.Sel.Name == "Pointer" {
			return types.I8Ptr
		}
	}
	t.Fatalf("unknown type %v", v)
	return nil
}
