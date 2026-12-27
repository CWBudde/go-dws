package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

// Test formatSource function
func TestFormatSource(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantContain string
		style       printer.Style
		wantErr     bool
	}{
		{
			name:        "simple variable declaration",
			input:       "var x:Integer:=42;",
			style:       printer.StyleDetailed,
			wantContain: "var x: Integer := 42",
			wantErr:     false,
		},
		{
			name:        "compact style",
			input:       "var x: Integer := 42;",
			style:       printer.StyleCompact,
			wantContain: "var x:Integer:=42",
			wantErr:     false,
		},
		{
			name:        "begin-end block",
			input:       "begin x:=1;y:=2;end;",
			style:       printer.StyleDetailed,
			wantContain: "begin\n  x := 1;\n  y := 2;\nend",
			wantErr:     false,
		},
		{
			name:    "syntax error",
			input:   "var x := ;",
			style:   printer.StyleDetailed,
			wantErr: true,
		},
		{
			name:        "empty input",
			input:       "",
			style:       printer.StyleDetailed,
			wantContain: "",
			wantErr:     false,
		},
		{
			name:        "multiple statements",
			input:       "var a:=1;var b:=2;",
			style:       printer.StyleDetailed,
			wantContain: "var a := 1;\nvar b := 2",
			wantErr:     false,
		},
		{
			name:        "if statement",
			input:       "if x>0 then y:=1;",
			style:       printer.StyleDetailed,
			wantContain: "if x > 0 then",
			wantErr:     false,
		},
		{
			name:        "function declaration",
			input:       "function Add(a,b:Integer):Integer;begin Result:=a+b;end;",
			style:       printer.StyleDetailed,
			wantContain: "function Add",
			wantErr:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.Options{
				Format:      printer.FormatDWScript,
				Style:       tt.style,
				IndentWidth: 2,
				UseSpaces:   true,
			}

			got, err := formatSource(tt.input, opts)

			if (err != nil) != tt.wantErr {
				t.Errorf("formatSource() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && !strings.Contains(got, tt.wantContain) {
				t.Errorf("formatSource() = %q, want to contain %q", got, tt.wantContain)
			}
		})
	}
}

// Test FormatBytes function
func TestFormatBytes(t *testing.T) {
	tests := []struct {
		name    string
		input   []byte
		wantErr bool
	}{
		{
			name:    "valid source",
			input:   []byte("var x:Integer:=42;"),
			wantErr: false,
		},
		{
			name:    "invalid source",
			input:   []byte("var x := ;"),
			wantErr: true,
		},
		{
			name:    "empty source",
			input:   []byte(""),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.DefaultOptions()
			got, err := FormatBytes(tt.input, opts)

			if (err != nil) != tt.wantErr {
				t.Errorf("FormatBytes() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && len(got) == 0 && len(tt.input) > 0 {
				t.Errorf("FormatBytes() returned empty result for non-empty input")
			}
		})
	}
}

// Test isFormattedCorrectly function
func TestIsFormattedCorrectly(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		want    bool
		wantErr bool
	}{
		{
			name:    "already formatted",
			source:  "var x: Integer := 42;",
			want:    true,
			wantErr: false,
		},
		{
			name:    "needs formatting",
			source:  "var x:Integer:=42;",
			want:    false,
			wantErr: false,
		},
		{
			name:    "syntax error",
			source:  "var x := ;",
			want:    false,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.DefaultOptions()
			got, err := isFormattedCorrectly(tt.source, opts)

			if (err != nil) != tt.wantErr {
				t.Errorf("isFormattedCorrectly() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && got != tt.want {
				t.Errorf("isFormattedCorrectly() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Test formatFile with temporary files
func TestFormatFile_ReadWrite(t *testing.T) {
	// Create temp directory
	tmpDir := t.TempDir()

	tests := []struct {
		name        string
		filename    string
		content     string
		wantChanged bool
		wantErr     bool
	}{
		{
			name:        "unformatted file",
			filename:    "unformatted.dws",
			content:     "var x:Integer:=42;",
			wantChanged: true,
			wantErr:     false,
		},
		{
			name:        "already formatted file (but with trailing semicolon)",
			filename:    "formatted.dws",
			content:     "begin\n  x := 1;\n  y := 2;\nend;",
			wantChanged: false,
			wantErr:     false,
		},
		{
			name:        "syntax error file",
			filename:    "error.dws",
			content:     "var x := ;",
			wantChanged: false,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create test file
			filePath := filepath.Join(tmpDir, tt.filename)
			if err := os.WriteFile(filePath, []byte(tt.content), 0644); err != nil {
				t.Fatalf("Failed to create test file: %v", err)
			}

			// Format the file
			opts := printer.DefaultOptions()
			changed, err := FormatFile(filePath, opts)

			if (err != nil) != tt.wantErr {
				t.Errorf("FormatFile() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && changed != tt.wantChanged {
				t.Errorf("FormatFile() changed = %v, want %v", changed, tt.wantChanged)
			}

			// Verify file was modified if expected
			if !tt.wantErr && tt.wantChanged {
				content, err := os.ReadFile(filePath)
				if err != nil {
					t.Fatalf("Failed to read formatted file: %v", err)
				}

				// File should be different from original
				if string(content) == tt.content {
					t.Errorf("File was not modified even though formatting changed")
				}
			}
		})
	}
}

// Test style options
func TestStyleOptions(t *testing.T) {
	input := "var x:Integer:=42;var y:String:=\"Hello\";"

	tests := []struct {
		name        string
		wantContain string
		style       printer.Style
	}{
		{
			name:        "detailed style",
			style:       printer.StyleDetailed,
			wantContain: "var x: Integer := 42;\nvar y: String",
		},
		{
			name:        "compact style",
			style:       printer.StyleCompact,
			wantContain: "var x:Integer:=42;var y:String",
		},
		{
			name:        "multiline style",
			style:       printer.StyleMultiline,
			wantContain: "var x: Integer := 42",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.Options{
				Format:      printer.FormatDWScript,
				Style:       tt.style,
				IndentWidth: 2,
				UseSpaces:   true,
			}

			got, err := formatSource(input, opts)
			if err != nil {
				t.Fatalf("formatSource() error = %v", err)
			}

			if !strings.Contains(got, tt.wantContain) {
				t.Errorf("Style %s: got %q, want to contain %q", tt.name, got, tt.wantContain)
			}
		})
	}
}

// Test indentation options
func TestIndentationOptions(t *testing.T) {
	input := "begin x:=1;end;"

	tests := []struct {
		name        string
		wantContain string
		indentWidth int
		useSpaces   bool
	}{
		{
			name:        "2 spaces",
			indentWidth: 2,
			useSpaces:   true,
			wantContain: "  x := 1;",
		},
		{
			name:        "4 spaces",
			indentWidth: 4,
			useSpaces:   true,
			wantContain: "    x := 1;",
		},
		{
			name:        "tabs",
			indentWidth: 1,
			useSpaces:   false,
			wantContain: "\tx := 1;",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.Options{
				Format:      printer.FormatDWScript,
				Style:       printer.StyleDetailed,
				IndentWidth: tt.indentWidth,
				UseSpaces:   tt.useSpaces,
			}

			got, err := formatSource(input, opts)
			if err != nil {
				t.Fatalf("formatSource() error = %v", err)
			}

			if !strings.Contains(got, tt.wantContain) {
				t.Errorf("Indentation %s: got %q, want to contain %q", tt.name, got, tt.wantContain)
			}
		})
	}
}

// Test complex constructs
func TestComplexConstructs(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantContain string
		wantErr     bool
	}{
		{
			name:        "nested if statements",
			input:       "if a then if b then c:=1;",
			wantContain: "if a then",
			wantErr:     false,
		},
		{
			name:        "for loop",
			input:       "for i:=1 to 10 do x:=x+i;",
			wantContain: "for i := 1 to 10 do",
			wantErr:     false,
		},
		{
			name:        "while loop",
			input:       "while x>0 do x:=x-1;",
			wantContain: "while x > 0 do",
			wantErr:     false,
		},
		{
			name:        "case statement",
			input:       "case x of 1:y:=1;2:y:=2;end;",
			wantContain: "case x of",
			wantErr:     false,
		},
		{
			name:        "try-except",
			input:       "try x:=1;except on E:Exception do y:=0;end;",
			wantContain: "try",
			wantErr:     false,
		},
		{
			name:        "array literal",
			input:       "var arr:=[1,2,3];",
			wantContain: "[1, 2, 3]",
			wantErr:     false,
		},
		{
			name:        "binary expressions",
			input:       "var result:=a+b*c-d/e;",
			wantContain: "a + b * c - d / e",
			wantErr:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.DefaultOptions()
			got, err := formatSource(tt.input, opts)

			if (err != nil) != tt.wantErr {
				t.Errorf("formatSource() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && !strings.Contains(got, tt.wantContain) {
				t.Errorf("formatSource() = %q, want to contain %q", got, tt.wantContain)
			}
		})
	}
}

func TestIdempotency(t *testing.T) {
	sources := []string{
		"begin x:=1;y:=2;end;",        // begin-end has trailing semicolon
		"if x>0 then begin y:=1;end;", // if with begin-end
		"for i:=1 to 10 do begin x:=x+i;end;",
	}

	for _, source := range sources {
		t.Run(source[:min(30, len(source))], func(t *testing.T) {
			opts := printer.DefaultOptions()

			formatted1, err := formatSource(source, opts)
			if err != nil {
				t.Fatalf("First format failed: %v", err)
			}

			formatted2, err := formatSource(formatted1, opts)
			if err != nil {
				t.Fatalf("Second format failed: %v", err)
			}

			if formatted1 != formatted2 {
				t.Errorf("Not idempotent:\nFirst:  %q\nSecond: %q", formatted1, formatted2)
			}
		})
	}
}

func TestFormatRoundTrip(t *testing.T) {
	const header = "\uFEFF// Δ\r\n"
	const branch = "{$IFDEF TEST}  8 (* kept *) {$ELSE}3{$ENDIF};"
	const call = "PrintLn(8 - (n - {offset} 1)); /* end */\r\n"
	for _, tc := range []struct{ name, source, detailed, compact, output string }{
		{"conditional and grouping", header + "var  n:=" + branch + "PrintLn(8-(n- {offset} 1)); /* end */\r\n",
			header + "var n :=" + branch + "\n" + call, header + "var n:=" + branch + call, "6\n"},
		{"inline loop variable", "for var i := 1 to 3 do PrintLn(i);",
			"for var i := 1 to 3 do\n  PrintLn(i);", "for var i:=1 to 3 do PrintLn(i);", "1\n2\n3\n"},
		{"repeat body", "var n:=2; repeat Dec(n); until n=0; PrintLn(n);",
			"var n := 2;\nrepeat\n  Dec(n);\nuntil n = 0;\nPrintLn(n);", "var n:=2;repeat Dec(n);until n = 0;PrintLn(n);", "0\n"},
		{"escaped identifier", "var &begin:=1; PrintLn(&begin);",
			"var &begin := 1;\nPrintLn(&begin);", "var &begin:=1;PrintLn(&begin);", "1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := runFormatProgram(t, tc.source, tc.output)
			for _, style := range []printer.Style{printer.StyleDetailed, printer.StyleCompact, printer.StyleMultiline} {
				t.Run(style.String(), func(t *testing.T) {
					opts := printer.DefaultOptions()
					opts.Style = style
					want := tc.detailed
					if style == printer.StyleCompact {
						want = tc.compact
					}
					formatted := checkFormatFile(t, tc.source, want, opts)
					if after := runFormatProgram(t, formatted, tc.output); !slices.Equal(before, after) {
						t.Errorf("expressions changed from %q to %q", before, after)
					}
				})
			}
		})
	}
}

func runFormatProgram(t *testing.T, source, want string) []string {
	t.Helper()
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Parse(source)
	if err != nil {
		t.Fatalf("parse %q: %v", source, err)
	}
	expressions := formatExpressions(program)
	result, err := engine.Eval(source)
	if err != nil {
		t.Fatalf("run %q: %v", source, err)
	}
	if result.Output != want {
		t.Errorf("run %q: got %q, want %q", source, result.Output, want)
	}
	return expressions
}

// Compare the parsed expression kinds and their parenthesized values without source positions.
func formatExpressions(program *ast.Program) []string {
	var expressions []string
	ast.Inspect(program, func(node ast.Node) bool {
		if expr, ok := node.(ast.Expression); ok {
			expressions = append(expressions, fmt.Sprintf("%T %s", expr, expr))
		}
		return true
	})
	return expressions
}

// Helper function for min
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Test processPath with files and directories
func TestProcessPath(t *testing.T) {
	tmpDir := t.TempDir()

	// Create test structure:
	// tmpDir/
	//   file1.dws
	//   file2.dws
	//   subdir/
	//     file3.dws
	//     ignored.txt

	file1 := filepath.Join(tmpDir, "file1.dws")
	file2 := filepath.Join(tmpDir, "file2.dws")
	subdir := filepath.Join(tmpDir, "subdir")
	file3 := filepath.Join(subdir, "file3.dws")
	ignored := filepath.Join(subdir, "ignored.txt")

	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatalf("Failed to create subdir: %v", err)
	}

	testContent := "var x:Integer:=42;"
	for _, file := range []string{file1, file2, file3, ignored} {
		if err := os.WriteFile(file, []byte(testContent), 0644); err != nil {
			t.Fatalf("Failed to create test file %s: %v", file, err)
		}
	}

	// Test processing single file
	t.Run("single file", func(t *testing.T) {
		// Reset fmtWrite and fmtList
		oldWrite := fmtWrite
		oldList := fmtList
		oldRecursive := fmtRecursive
		defer func() {
			fmtWrite = oldWrite
			fmtList = oldList
			fmtRecursive = oldRecursive
		}()

		fmtWrite = false
		fmtList = true
		fmtRecursive = false

		opts := printer.DefaultOptions()

		// Capture stdout
		var buf bytes.Buffer
		oldStdout := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w

		err := processPath(file1, opts)

		w.Close()
		os.Stdout = oldStdout
		buf.ReadFrom(r)

		if err != nil {
			t.Errorf("processPath() error = %v", err)
		}
	})

	// Test processing directory without -r flag
	t.Run("directory without recursive", func(t *testing.T) {
		oldRecursive := fmtRecursive
		defer func() { fmtRecursive = oldRecursive }()
		fmtRecursive = false

		opts := printer.DefaultOptions()
		err := processPath(tmpDir, opts)

		if err == nil {
			t.Error("Expected error when processing directory without -r flag")
		}
	})
}

// Test error handling
func TestErrorHandling(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name:   "unclosed string",
			source: `var s := "unclosed`,
		},
		{
			name:   "invalid token",
			source: "var x := @#$%;",
		},
		{
			name:   "incomplete statement",
			source: "var x :=",
		},
		{
			name:   "missing semicolon",
			source: "var x := 1 var y := 2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := printer.DefaultOptions()
			_, err := formatSource(tt.source, opts)

			if err == nil {
				t.Error("Expected error for invalid source, got nil")
			}
		})
	}
}

// Benchmark formatting
func BenchmarkFormatSource(b *testing.B) {
	source := `
var x: Integer := 42;
var y: String := "Hello";

function Add(a, b: Integer): Integer;
begin
  Result := a + b;
end;

begin
  x := Add(x, 1);
  PrintLn(x);
end;
`
	opts := printer.DefaultOptions()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = formatSource(source, opts)
	}
}

// Benchmark formatting with compact style
func BenchmarkFormatSourceCompact(b *testing.B) {
	source := `
var x: Integer := 42;
var y: String := "Hello";
begin
  x := x + 1;
  PrintLn(x);
end;
`
	opts := printer.Options{
		Format:      printer.FormatDWScript,
		Style:       printer.StyleCompact,
		IndentWidth: 0,
		UseSpaces:   true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = formatSource(source, opts)
	}
}

func TestFormatFile_Trivia(t *testing.T) {
	for _, tt := range []struct{ name, input, want string }{
		{"unresolved include", "{$I 'missing.inc'} var n:=1;", "{$I 'missing.inc'} var n := 1;"},
		{"BOM and decoded literal", "\uFEFF{Δ} Var s:='it''s'#33(*é*); // ok\r\n", "\uFEFF{Δ} var s := \"it's!\"(*é*); // ok\r\n"},
		{"inline conditional", "var n:={$IFDEF TEST}  42 {$ELSE}1{$ENDIF};", "var n :={$IFDEF TEST}  42 {$ELSE}1{$ENDIF};"},
		{"comment only", "// only\r\n{ eof }", "// only\r\n{ eof }"},
		{"no active tokens", "{$IFDEF TEST}n:=3;{$ENDIF}", "{$IFDEF TEST}n:=3;{$ENDIF}"},
		{"trailing directive", "var x:=3;{$INCLUDE_ONCE 'x.inc'}", "var x := 3;{$INCLUDE_ONCE 'x.inc'}"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkFormatFile(t, tt.input, tt.want, printer.DefaultOptions())
		})
	}
}

func checkFormatFile(t *testing.T, input, want string, opts printer.Options) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.dws")
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := FormatBytes([]byte(input), opts)
	if err != nil || string(preview) != want {
		t.Errorf("preview %q, %v, want %q", preview, err, want)
	}
	var got []byte
	for _, wantChanged := range []bool{input != want, false} {
		if changed, err := FormatFile(path, opts); err != nil || changed != wantChanged {
			t.Fatalf("FormatFile = %v, %v, want changed=%v", changed, err, wantChanged)
		}
		got, err = os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v, want %q", got, err, want)
		}
	}
	return string(got)
}

func TestFormatBytes_EmbeddedNUL(t *testing.T) {
	input := []byte("PrintLn(1);\x00PrintLn(2);")
	out, err := FormatBytes(input, printer.DefaultOptions())
	if err == nil || !strings.Contains(err.Error(), "Unexpected NUL byte at 1:12") || len(out) != 0 {
		t.Fatalf("wanted a positioned error and no truncated preview, got %q, %v", out, err)
	}
}
