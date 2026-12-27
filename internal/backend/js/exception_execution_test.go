package js_test

import "testing"

func TestEmit_ExceptionPrograms(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"nested handlers and rethrow", `try
  try
    raise Exception.Create('outer');
  except
    on e: Exception do begin
      PrintLn(e.Message);
      try
        raise Exception.Create('inner')
      except
        on f: Exception do PrintLn(f.Message);
      end;
      raise;
    end;
  end;
except
  on ex: Exception do PrintLn(ex.Message);
end;`, "outer\ninner\nouter\n"},
		{"typed handlers", `type EFirst = class(Exception) end;
type ESecond = class(Exception) end;
try
  raise new ESecond('message')
except
  on a: EFirst do PrintLn('wrong type');
  on b: ESecond do PrintLn(b.ClassName + ' ' + b.Message);
  on c: Exception do PrintLn('wrong handler');
end;`, "ESecond message\n"},
		{"unmatched handler", `type EFirst = class(Exception) end;
try
  try
    raise Exception.Create('fallback')
  except
    on a: EFirst do PrintLn('wrong handler');
  end;
except
  on e: Exception do PrintLn(e.Message);
end;`, "fallback\n"},
		{"else and finally", `type ESpecific = class(Exception) end;
try
  raise Exception.Create('base')
except
  on e: ESpecific do PrintLn('wrong')
  else PrintLn('fallback');
finally
  PrintLn('finally');
end;
PrintLn('done');`, "fallback\nfinally\ndone\n"},
		{"normal path finally", `try
  PrintLn('body')
except
  PrintLn('wrong')
finally
  PrintLn('finally');
end;`, "body\nfinally\n"},
		{"cleanup during unwind", `try
  try
    raise Exception.Create('error')
  finally
    PrintLn('cleanup');
  end;
except
  on e: Exception do PrintLn(e.Message);
end;`, "cleanup\nerror\n"},
		{"cleanup raises", `try
  try
    raise Exception.Create('first')
  finally
    raise Exception.Create('replacement')
  end;
except
  on e: Exception do PrintLn(e.Message);
end;`, "replacement\n"},
		{"cleanup updates result", `function F: Integer;
begin
  try
    try Exit(20) finally Inc(Result) end;
  finally
    Result *= 2;
  end;
end;
PrintLn(F());`, "42\n"},
		{"cleanup replaces return value", `function F: Integer;
begin
  try Exit(1) finally Result := 2 end;
end;
PrintLn(F());`, "2\n"},
		{"cleanup cancels return", `function F: Integer;
begin
  try Exit(1) finally raise Exception.Create('cancel') end;
end;
try PrintLn(F()) except on e: Exception do PrintLn(e.Message) end;`, "cancel\n"},
		{"break and continue", `for var i := 1 to 5 do
  try
    if i = 2 then continue;
    if i = 4 then break;
    PrintLn(i);
  finally
    PrintLn(10 + i);
  end;
PrintLn('done');`, "1\n11\n12\n3\n13\n14\ndone\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execute(t, emit(t, checked(t, tc.source, "")), ".js", tc.want, "")
		})
	}
}
