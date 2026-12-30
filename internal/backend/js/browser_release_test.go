package js_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/ir/browser"
)

func TestBrowserLinkingReusesVerifiedProgram(t *testing.T) {
	page := browser.NewProgram()
	page.Module = checked(t, `
		procedure Unused; begin Print('dead-routine'); end;
		var x := 17;
		Print(x-2); Print(38-7); Print(23 div 2);
	`, "")
	before := ir.Dump(page.Module)
	render := func(opts js.BrowserOptions) []string {
		t.Helper()
		fragments, err := js.EmitBrowser(page, 1, 0, opts)
		if err != nil {
			t.Fatal(err)
		}
		if ir.Dump(page.Module) != before {
			t.Fatal("emission modified the input graph")
		}
		return fragments
	}
	plain := render(js.BrowserOptions{})
	opts := js.BrowserOptions{Optimize: true, SmartLink: true}
	linked := render(opts)
	if !strings.Contains(plain[0], "dead-routine") || strings.Contains(linked[0], "dead-routine") ||
		!strings.Contains(linked[0], "31n") || !strings.Contains(linked[0], "$divisor(") {
		t.Fatal("expected a folded subtraction, a checked division and no dead routine")
	}
	if !slices.Equal(linked, render(opts)) || !slices.Equal(plain, render(js.BrowserOptions{})) {
		t.Fatal("ordinary or linked output changed after repeated emission")
	}
}
