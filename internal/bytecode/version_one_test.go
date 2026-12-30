package bytecode

import (
	"os"
	"strings"
	"testing"
)

func TestArtifactRejectsVersionOne(t *testing.T) {
	data, err := os.ReadFile("../../cmd/dwscript/testdata/v1.dwc")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(data)
	if p != nil || err == nil || !strings.Contains(err.Error(), "1.0") || !strings.Contains(err.Error(), "recompile from source") {
		t.Fatalf("version 1: %v", err)
	}
}
