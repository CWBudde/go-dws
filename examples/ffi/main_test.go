package main

import (
	"os"
	"strings"
	"testing"
)

func TestDemo_DefaultChecking(t *testing.T) {
	source, err := os.ReadFile("demo.dws")
	if err != nil {
		t.Fatal(err)
	}
	engine, err := newDemoEngine()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Compile("Add('wrong', 1);"); err == nil {
		t.Fatal("expected type checking to reject a string argument to Add")
	}
	engine.SetOutput(nil)

	result, err := engine.Eval(string(source))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"  Power(2, 10) = 1024",
		"  Join(parts, \" | \") = \"a | b | c | d\"",
		"  SumArray([1..10]) = 55",
		"  MightPanic(true) caught panic",
		"  Config.version = 1.0.0",
		"  Format result = Hello Alice, you are 30 years old!",
		"  SafeDivide(10, 0) raised: division by zero",
		"  MaxArray([]) raised: empty array",
		"=== Demo Complete ===",
	} {
		if !strings.Contains(result.Output, line+"\n") {
			t.Errorf("missing demo line %q", line)
		}
	}
}
