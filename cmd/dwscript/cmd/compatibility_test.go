package cmd

import (
	"strings"
	"testing"
)

func TestRunDWScriptCompatibility(t *testing.T) {
	flag := runCmd.Flags().Lookup("dwscript-compatibility")
	if flag == nil || flag.DefValue != "false" {
		t.Fatal("missing opt-in compatibility flag")
	}
	old := flag.Value.String()
	t.Cleanup(func() {
		if err := flag.Value.Set(old); err != nil {
			t.Error(err)
		}
	})
	if err := flag.Value.Set("true"); err != nil {
		t.Fatal(err)
	}
	out, err := captureRun(t, "type TProc = procedure; procedure Take(lazy action: TProc); begin action(); end;", nil, func() { compileOnly = true })
	if err == nil || !strings.Contains(out, "Lazy parameter cannot be a function pointer") {
		t.Fatalf("output=%q err=%v", out, err)
	}
}
