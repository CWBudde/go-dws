package dwscript

import (
	"fmt"
	"testing"
)

func TestStatementOutcomes(t *testing.T) {
	check := func(name, source, want string) {
		t.Run(name, func(t *testing.T) {
			engine, err := New()
			if err != nil {
				t.Fatal(err)
			}
			if got := runExceptionScript(t, engine, source); got != want {
				t.Errorf("output %q, want %q", got, want)
			}
		})
	}

	// Each loop gets two iterations unless the first one terminates it.
	// A and B mark cleanup, x/y/z mark fallthrough inside each block.
	// A pending exception can suppress Print, so the handler also checks
	// a counter for statements incorrectly executed while unwinding.
	for _, loop := range []struct{ name, head, tail string }{
		{"ascending", "for var i := 1 to 2 do begin", "end"},
		{"descending", "for var i := 2 downto 1 do begin", "end"},
		{"for in", "for var i in [1,2] do begin", "end"},
		{"while", "while hits < 2 do begin", "end"},
		{"repeat", "repeat", "until hits >= 2"},
	} {
		for _, signal := range []struct{ name, stmt, want string }{
			{"ordinary", "Print('v')", "1vxAyBz2vxAyBzD0!"},
			{"break", "break", "1ABD0!"},
			{"continue", "continue", "1AB2ABD0!"},
			{"exit", "Exit(Inner())", "1IAB7!"},
			{"raise", "raise Exception.Create('stop')", "1ABC0!"},
			{"error", "Print(1 div zero)", "1ABC0!"},
		} {
			source := fmt.Sprintf(`
				var zero := 0; var tails := 0;
				function Inner: Integer; begin Print('I'); Result := 7; end;
				function Outer: Integer;
				begin
					var hits := 0;
					%s
						Inc(hits); Print(hits);
						try
							try %s; Inc(tails); Print('x'); finally Print('A'); end;
							Inc(tails); Print('y');
						finally Print('B'); end;
						Inc(tails); Print('z');
					%s;
					Inc(tails); Print('D');
				end;
				try Print(Outer()); except on E: Exception do begin Print('C'); Print(tails); end; end;
				Print('!');
			`, loop.head, signal.stmt, loop.tail)
			check(loop.name+"/"+signal.name, source, signal.want)
		}
	}

	for _, tc := range []struct{ name, stmt, want string }{
		{"failed exit argument", "Exit(Fail())", "ABC8!0"},
		{"failed exit division", "Exit(1 div zero)", "ABC8!0"},
		{"if condition", "if BadCondition() then Inc(count) else Inc(count)", "ABC8!0"},
		{"case selector", "case Fail() of 1: Inc(count); else Inc(count); end", "ABC8!0"},
		{"for in collection", "for var i in BadString() step Other() do Inc(count)", "ABC8!0"},
		{"repeat condition", "repeat Inc(count) until BadCondition()", "ABC8!1"},
		{"while condition", "while BadCondition() do Inc(count)", "ABC8!0"},
		{"for start", "for var i := Fail() to Other() do Inc(count)", "ABC8!0"},
		{"for end", "for var i := 1 to Fail() step Other() do Inc(count)", "ABC8!0"},
	} {
		check(tc.name, `
			var zero := 0; var count := 0;
			function Fail: Integer; begin raise Exception.Create('stop'); end;
			function BadCondition: Boolean; begin raise Exception.Create('stop'); end;
			function BadString: String; begin raise Exception.Create('stop'); end;
			function Other: Integer; begin Inc(count); Result := 1; end;
			function Outer: Integer;
			begin
				Result := 7;
				try
					try
						try `+tc.stmt+`; Inc(count); finally Print('A'); end;
						Inc(count);
					finally Print('B'); end;
					Inc(count);
				except on E: Exception do Print('C'); end;
				Inc(Result);
			end;
			Print(Outer()); Print('!'); Print(count);
		`, tc.want)
	}

	check("failed raise argument", `
		function Fail: Exception; begin raise Exception.Create('pending'); end;
		try
			try
				try raise Fail(); finally Print('A'); end;
			finally Print('B'); end;
		except on E: Exception do Print(E.Message); end;
	`, "ABpending")
	check("caught exit error", `
		var zero := 0;
		function Outer: Integer;
		begin
			Result := 7;
			try Exit(1 div zero); except on E: Exception do Print('C'); end;
			Inc(Result);
		end;
		Print(Outer()); Print('!');
	`, "C8!")
	check("cleanup overrides exit", `
		function Outer: Integer;
		begin
			try
				try Exit(7); finally Print('A'); raise Exception.Create('stop'); end;
			finally Print('B'); end;
			Print('bad');
		end;
		try Print(Outer()); except on E: Exception do Print(E.Message); end;
		Print('!');
	`, "ABstop!")
	check("implicit routine call", `
		var zero := 0;
		function Fail: Integer; begin Print(1 div zero); end;
		try Print(Fail); Print('bad'); except on E: Exception do Print('C'); end;
		Print('!');
	`, "C!")
	check("helper", `
		type T = helper for Integer
			function GetNumber: Integer; begin Exit(7); end;
		end;
		var i := 1; Print(i.GetNumber()); Print('!');
	`, "7!")
	check("class property", `
		type T = class
			class function GetNumber: Integer; begin Exit(7); end;
			class property Number: Integer read GetNumber;
		end;
		Print(T.Number); Print('!');
	`, "7!")
	check("implicit destructor exit", `
		type T = class
			destructor Destroy; override;
			begin
				for var i := 1 to 3 do begin if i = 2 then exit; Print('d'); end;
			end;
		end;
		procedure Clear; begin var o := new T; o := nil; Print('A'); end;
		Clear; Print('B');
		var o := new T; o := nil; Print('C');
	`, "dABdC")
	check("destructor during pending transfer", `
		type T = class
			destructor Destroy; override; begin Print('a'); Print('b'); end;
		end;
		function Leave: Integer; begin begin var o := new T; Exit(1); end; Result := 9; end;
		function Loop: Integer;
		begin
			for var i := 1 to 3 do begin
				var o := new T;
				if i = 1 then continue;
				break;
			end;
			Result := 2;
		end;
		Print(Leave()); Print(Loop());
	`, "ab1abab2")
}
