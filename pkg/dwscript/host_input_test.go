package dwscript

import (
	"errors"
	"io"
	"testing"
)

func TestHostInputExpression(t *testing.T) {
	const wrapper = "function GetLine: String; begin Result := ReadLine(); end; "
	const pair = "function Pair(x,y: String): String; begin Result := x+y; end; "
	const require = "procedure F; require ReadLine() = 'ok'; begin PrintLn('body'); end; "
	const ensure = "procedure F; begin PrintLn('body'); ensure ReadLine() = 'ok'; end; "
	const handle = "try F(); except on E: EHost do PrintLn(E.Message); on E: Exception do PrintLn('contract'); end;"
	const message = "input failed"
	const failed = "ERROR: " + message

	for _, tc := range []struct {
		name, source, output, diagnostic string
		failAt, wantReads                int
	}{
		{"success", "PrintLn('Hello, ' + ReadLine() + ReadLine());", "Hello, AB\n", "", 0, 2},
		{"direct", "PrintLn(ReadLine());", "", failed, 1, 1},
		{"right", "PrintLn('before'); PrintLn('Hello, ' + ReadLine());", "before\n", failed, 1, 1},
		{"left", "PrintLn(ReadLine() + ReadLine());", "", failed, 1, 1},
		{"builtin arguments", "PrintLn(ReadLine(), ReadLine());", "", failed, 1, 1},
		{"function arguments", pair + "PrintLn(Pair(ReadLine(), ReadLine()));", "", failed, 1, 1},
		{"array", "var a := [ReadLine(), ReadLine()]; PrintLn(a.Length);", "", failed, 1, 1},
		{"wrapper", wrapper + "PrintLn(GetLine(), GetLine());", "", failed + "\n [line: 1, column: 68]", 1, 1},
		{"map", "PrintLn(['x', 'y'].Map(lambda (s: String) => s + ReadLine()).Join(','));", "xA,yB\n", "", 0, 2},
		{"map failure", "PrintLn(['x', 'y'].Map(lambda (s: String) => s + ReadLine()).Join(','));", "", failed, 1, 1},
		{"map handler", `
			try PrintLn(['x', 'y'].Map(lambda (s: String) => s + ReadLine()).Join(','));
			except on E: EHost do PrintLn(E.Message); end;`, "input failed\n", "", 1, 1},
		{"local handler", `
			function GetLine: String;
			begin
				try Result := ReadLine() + ReadLine();
				except on E: EHost do Result := E.Message; end;
			end;
			PrintLn(GetLine());`, "input failed\n", "", 1, 1},
		{"catch", `
			try PrintLn(ReadLine() + ReadLine());
			except on E: EHost do PrintLn(E.Message); end;
			PrintLn(ReadLine());`, "input failed\nB\n", "", 1, 2},
		{"require host error", require + handle, "input failed\n", "", 1, 1},
		{"ensure host error", ensure + handle, "body\ninput failed\n", "", 1, 1},
		{"require false", require + handle, "contract\n", "", 0, 1},
		{"ensure false", ensure + handle, "body\ncontract\n", "", 0, 1},
		{"assignment", "var s := 'safe'; try s := ReadLine(); except on E: EHost do PrintLn(s); end;", "safe\n", "", 1, 1},
		{"finally", "try PrintLn(ReadLine() + ReadLine()); finally PrintLn('done'); end;", "done\n", failed, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := New(WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			reads := 0
			err = engine.RegisterFunction("ReadLine", func() (string, error) {
				reads++
				if reads == tc.failAt {
					return "", errors.New(message)
				}
				if reads == 1 {
					return "A", nil
				}
				return "B", nil
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.source)
			if reads != tc.wantReads {
				t.Errorf("reads = %d, want %d", reads, tc.wantReads)
			}
			wantSuccess := tc.diagnostic == ""
			if !wantSuccess {
				var failure *RuntimeError
				if !errors.As(err, &failure) || failure.Message != tc.diagnostic {
					t.Errorf("error = %v, want %q", err, tc.diagnostic)
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if result == nil || result.Success != wantSuccess || result.Output != tc.output {
				t.Errorf("result = %+v, want success %t and output %q", result, wantSuccess, tc.output)
			}
		})
	}
}

func TestHostInputAfterHandledWriteFailure(t *testing.T) {
	writer := outputWriteFunc(func(string) (int, error) { return 0, io.ErrClosedPipe })
	engine, err := New(WithOutput(writer))
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	if err := engine.RegisterFunction("ReadLine", func() (string, error) {
		reads++
		return "", errors.New("input failed")
	}); err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval("try PrintLn('failed'); except end; PrintLn(ReadLine(), ReadLine());")
	checkOutputFailure(t, result, err, io.ErrClosedPipe)
	if reads != 1 {
		t.Errorf("reads = %d, want 1 after the writer error was handled", reads)
	}
}
