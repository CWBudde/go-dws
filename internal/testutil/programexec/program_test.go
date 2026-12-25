package programexec

import "testing"

func TestScriptFailure_EmptyMessage(t *testing.T) {
	if f := scriptFailure(`{"message":"","line":1,"column":3}` + "\n"); f == nil || f.Message != "" {
		t.Fatal(f)
	}
	for _, value := range []string{"null", "0", "true", "{}", "[]"} {
		if f := scriptFailure(`{"message":` + value + `,"line":1,"column":3}` + "\n"); f != nil {
			t.Fatal(f)
		}
	}
}
