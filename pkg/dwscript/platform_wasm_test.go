//go:build js && wasm

package dwscript

import "testing"

func TestEngine_DefaultWASMFileSystem(t *testing.T) {
	first, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	fs := first.FS()
	if err := fs.WriteFile("sample.txt", []byte("first")); err != nil {
		t.Fatal(err)
	}
	if !fs.Exists("sample.txt") {
		t.Fatal("sample.txt missing from the filesystem that accepted the write")
	}
	if !first.FS().Exists("sample.txt") {
		t.Error("a second FS call lost sample.txt")
	}

	program, err := first.Compile(`PrintLn(LoadTextFromFile('sample.txt'));`)
	if err != nil {
		t.Fatal(err)
	}
	checkRun := func(engine *Engine, output string) {
		t.Helper()
		got, err := engine.Run(program)
		want := Result{Success: true, Output: output}
		if err != nil || got == nil || *got != want {
			t.Errorf("Run = %+v, %v, want %+v", got, err, want)
		}
	}
	checkRun(first, "first\n")
	checkRun(first, "first\n")

	second, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	if second.FS().Exists("sample.txt") {
		t.Fatal("second engine can see the first engine's file")
	}
	if err := second.FS().WriteFile("sample.txt", []byte("second")); err != nil {
		t.Fatal(err)
	}
	checkRun(second, "second\n")
	checkRun(first, "first\n")
}
