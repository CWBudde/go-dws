package fixtureconfig

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/builtins"
)

func TestUsesScriptClock(t *testing.T) {
	for _, tc := range []struct {
		category, path string
		want           bool
	}{
		{"FunctionsGlobalVars", filepath.Join("fixtures", "FunctionsGlobalVars", "inc_expire.pas"), true},
		{"FunctionsGlobalVars", "inc_expire.pas", true},
		{"FunctionsGlobalVars", "basic.pas", false},
		{"SimpleScripts", "inc_expire.pas", false},
	} {
		if got := UsesScriptClock(tc.category, tc.path); got != tc.want {
			t.Errorf("UsesScriptClock(%q, %q) = %t, want %t", tc.category, tc.path, got, tc.want)
		}
	}
}

func TestScriptClock_PerRunExpiration(t *testing.T) {
	first, second := NewScriptClock(), NewScriptClock()
	if first.GlobalVars() == second.GlobalVars() || first.GlobalVars() == builtins.DefaultGlobalVars {
		t.Fatal("each run needs its own global store")
	}
	start := first.Now()
	for _, clock := range []*ScriptClock{first, second} {
		clock.GlobalVars().Write("test", builtins.GlobalVarValue{Kind: builtins.GlobalVarInteger, Int: 1}, 0.001)
	}
	first.Sleep(-time.Millisecond)
	first.Sleep(0)
	first.Sleep(time.Millisecond - time.Nanosecond)
	if _, ok := first.GlobalVars().Read("test"); !ok {
		t.Fatal("expired before the 1 ms boundary")
	}
	first.Sleep(time.Nanosecond)
	if got := first.Now().Sub(start); got != time.Millisecond {
		t.Fatalf("script time advanced by %s, want 1 ms", got)
	}
	if _, ok := first.GlobalVars().Read("test"); ok {
		t.Fatal("still live on the 1 ms boundary")
	}
	if _, ok := second.GlobalVars().Read("test"); !ok {
		t.Fatal("Sleep advanced another run's clock")
	}
}
