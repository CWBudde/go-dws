package dwscript

import "testing"

func TestEngine_ExceptionObjectLifetime(t *testing.T) {
	const fixture = interfaceFixture + `
 type EBox = class(Exception)
   Item: IInterface;
   destructor Destroy; override; begin PrintLn('release ' + Message) end;
 end;
 procedure Fail;
 begin
   var problem := EBox.Create('original');
   problem.Item := Make;
   raise problem;
 end;
`
	for _, tc := range []struct{ name, body, want string }{
		{"empty handler", `try raise EBox.Create('direct'); except end;`, "release direct\n"},
		{"clear last alias in handler", `
 var problem := EBox.Create('original');
 problem.Item := Make;
 try raise problem;
 except on E: EBox do begin
   problem := nil;
   PrintLn(E.Message);
 end end;`, "original\nrelease original\ndrop\n"},
		{"field escapes handler", `
 var saved: IInterface;
 try Fail;
 except on E: EBox do begin
   saved := E.Item;
   PrintLn(E.Message);
 end end;
 PrintLn('saved');
 saved := nil;`, "original\nrelease original\nsaved\ndrop\n"},
		{"caught object escapes handler", `
 type EChild = class(Exception)
   Child: TBox;
 end;
 procedure RaiseChild;
 begin
   var problem := EChild.Create('child');
   problem.Child := new TBox;
   raise problem;
 end;
 var saved: EChild;
 try RaiseChild; except on E: EChild do saved := E; end;
 PrintLn(saved.Message);
 saved := nil;`, "child\ndrop\n"},
		{"bare re-raise through finally", `
 try
   try
     try Fail; except PrintLn('caught'); raise; end;
   finally PrintLn(ExceptObject.Message); end;
 except on E: EBox do PrintLn(Assigned(E.Item)); end;`, "caught\noriginal\nTrue\nrelease original\ndrop\n"},
		{"re-raise caught object", `
 try
   try Fail; except on E: EBox do raise E; end;
 except PrintLn(ExceptObject.Message); end;`, "original\nrelease original\ndrop\n"},
		{"nested handler catches re-raise", `
 try Fail;
 except on E: EBox do begin
   try raise E; except PrintLn('inner'); end;
   PrintLn(E.Message);
 end end;`, "inner\noriginal\nrelease original\ndrop\n"},
		{"handler replaces exception", `
 try
   try Fail; except raise EBox.Create('replacement'); end;
 except PrintLn(ExceptObject.Message); end;`, "release original\ndrop\nreplacement\nrelease replacement\n"},
		{"finally replaces exception", `
 try
   try Fail; finally raise EBox.Create('replacement'); end;
 except PrintLn(ExceptObject.Message); end;`, "release original\ndrop\nreplacement\nrelease replacement\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, fixture+tc.body+" PrintLn('after');", tc.want+"after\n")
		})
	}
}
