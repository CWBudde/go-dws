package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_ClassUnitVisibility(t *testing.T) {
	t.Run("classes declared in a unit", func(t *testing.T) {
		const name = "class_scoping1.pas"
		source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "SimpleScripts", name))
		if err != nil {
			t.Fatal(err)
		}
		assertDiagnostics(t, string(source), name, []string{
			`Warning: Unit name does not match file name [line: 1, column: 6]`,
		})
	})
	t.Run("classes declared in a script", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "class_scoping1.pas"), "class_scoping1.pas",
			fixtureExpectation(t, "class_scoping1.txt"))
	})
	const owner = `unit Owner;
interface
type TBase = class
  protected
    Field: Integer;
  private
    procedure Secret;
end;
implementation
procedure TBase.Secret; begin end;
`
	for _, tc := range []struct{ name, local, peer, want string }{
		{"unit implementation peers", `type TPeer = class
  procedure Run(b: TBase); begin PrintLn(b.Field); b.Secret; end;
end;`, "", ""},
		{"free routine", `procedure Run(b: TBase); begin b.Secret; end;`, "", `Member symbol "Secret" is not visible from this scope`},
		{"other unit", "", `type TPeer = class
  procedure Run(b: TBase); begin PrintLn(b.Field); end;
end;`, `Member symbol "Field" is not visible from this scope`},
		{"descendant protected", "", `type TChild = class(TBase)
  procedure Run(b: TBase); begin PrintLn(b.Field); end;
end;`, ""},
		{"descendant private", "", `type TChild = class(TBase)
  procedure Run(b: TBase); begin b.Secret; end;
end;`, `Member symbol "Secret" is not visible from this scope`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, source := range map[string]string{
				"Owner.pas": owner + tc.local + "\nend.",
				"Peer.pas":  "unit Peer; interface uses Owner; implementation\n" + tc.peer + "\nend.",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result := Compile("uses Peer;", filepath.Join(dir, "main.pas"), semantic.HintsLevelDisabled)
			got := result.DiagnosticStrings()
			if tc.want == "" {
				if !result.SemanticSuccessful || len(got) > 0 {
					t.Fatalf("unexpected diagnostics: %s", got)
				}
			} else if !result.HasFatalDiagnostics() || len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("expected %q, got %s", tc.want, got)
			}
		})
	}
}
