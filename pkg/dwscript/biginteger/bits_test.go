package biginteger_test

import "testing"

func TestBigIntegerBits(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"boundaries", `var a:BigInteger;
a.SetBit(0); a.SetBit(31); a.SetBit(32); a.SetBit(63); a.SetBit(64);
PrintLn(a.ToHex); PrintLn(a.PopCount); PrintLn(a.BitLength);
PrintLn(a.TestBit(63)); PrintLn(a.TestBit(64)); PrintLn(a.TestBit(65));
a.ClearBit(64); a.SetBit(32,False); PrintLn(a.ToHex); PrintLn(a.BitLength);`,
			"18000000180000001\n5\n65\nTrue\nTrue\nFalse\n8000000080000001\n64\n"},
		{"copies", `procedure Change(a:BigInteger); begin a.SetBit(2); PrintLn(a); end;
procedure Update(var a:BigInteger); begin a.SetBit(2, True); end;
var x:=BigInteger(2); var y:=x; x.SetBit(80); x.ClearBit(1); PrintLn(x.ToHex); PrintLn(y); Change(y); PrintLn(y); Update(y); PrintLn(y);`,
			"100000000000000000000\n2\n6\n2\n6\n"},
		{"field and index", `type R=record n:BigInteger; end;
var calls:=0;
function Index:Integer; begin Inc(calls); Result:=0; end;
var a:array [0..1] of R; a[Index()].n.SetBit(8); PrintLn(calls);
var b:=a[0]; a[0].n.ClearBit(8); PrintLn(a[0].n); PrintLn(b.n);`, "1\n0\n256\n"},
		{"sign", `var a:=BigInteger(-1); PrintLn(a.BitLength); PrintLn(a.PopCount); a.ClearBit(64);
PrintLn(a); PrintLn(a.TestBit(64)); PrintLn(a.TestBit(65)); PrintLn(a.TestBit(High(Integer)));
a.SetBit(64); PrintLn(a); PrintLn(BigInteger(1).TestBit(High(Integer)));`, "1\n-1\n-18446744073709551617\nFalse\nTrue\nTrue\n-1\nFalse\n"},
		{"saved helper", `type P=procedure(n:Integer);
var a:=BigInteger(3); var f:P:=a.ClearBit; a+=4; f(1); PrintLn(a);
var b:array [Integer] of BigInteger; b[12].SetBit(32); PrintLn(b[12]);`, "5\n4294967296\n"},
		{"saved index", `type P=procedure(n: Integer);
var a:array [0..1] of BigInteger; var calls:=0;
function Idx:Integer; begin Inc(calls); Result:=0; end;
var f:P:=a[Idx()].ClearBit;
a[0]:=BigInteger(7); f(1); PrintLn(a[0]); PrintLn(calls);`, "5\n1\n"},
		{"saved field", `type R=record n:BigInteger; end; type P=procedure(n:Integer);
var a:R; a.n:=BigInteger(3); var f:P:=a.n.ClearBit;
var b:R; b.n:=BigInteger(7); a:=b; f(0); PrintLn(a.n); PrintLn(b.n);`, "6\n7\n"},
		{"saved nested field", `type R=record n:BigInteger; end; type Rec=record inner:R; end; type P=procedure(n:Integer);
var a:Rec; var f:P:=a.inner.n.ClearBit; var b:Rec; b.inner.n:=BigInteger(7);
a:=b; f(1); PrintLn(a.inner.n); PrintLn(b.inner.n);`, "5\n7\n"},
		{"saved indexed field", `type R=record n:BigInteger; end; type P=procedure(n:Integer);
var calls:=0; function Idx:Integer; begin Inc(calls); Result:=0; end;
var a:array of R; a.SetLength(1); a[0].n:=BigInteger(3);
var f:P:=a[Idx()].n.ClearBit; var b:R; b.n:=BigInteger(7); a[0]:=b; f(0); PrintLn(a[0].n);
a.SetLength(0); try f(0); except PrintLn('stale'); end; PrintLn(calls);`, "6\nstale\n1\n"},
		{"direct field replacement", `type R=record n:BigInteger; end; var a,b:R; b.n:=BigInteger(8);
function Side:Integer; begin a:=b; Result:=0; end;
a.n.SetBit(Side()); PrintLn(a.n); PrintLn(b.n);`, "9\n8\n"},
		{"live receiver", `var n:=BigInteger(3);
function Side:Integer; begin n:=BigInteger(8); Result:=0; end;
n.SetBit(Side()); PrintLn(n);`, "9\n"},
		{"bad index", `var a:=BigInteger(7);
try a.SetBit(-1); except PrintLn('set'); end;
try a.ClearBit(-1); except PrintLn('clear'); end;
try PrintLn(a.TestBit(-1)); except PrintLn('test'); end;
try a.SetBit(10000000000); except on E:Exception do if E.Message.StartsWith('invalid bit index 10000000000') then PrintLn('large'); end;
PrintLn(a);`, "set\nclear\ntest\nlarge\n7\n"},
	})
	e := engine(t)
	for _, src := range []string{"BigInteger(1).SetBit(8);", "type P=procedure(n: Integer); var f:P:=BigInteger(1).ClearBit;", "procedure F(const a: BigInteger); begin a.ClearBit(0); end;", "var n: Integer; n.SetBit(1);"} {
		if _, err := e.Compile(src); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

func TestBigIntegerBlob(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"magnitude bytes", `PrintLn(String(BigInteger(0).ToBlobParameter)='');
PrintLn(String(BigInteger(128).ToBlobParameter)=#$80);
PrintLn(String(BigInteger(254).ToBlobParameter)=#$fe);
PrintLn(String(BigInteger(255).ToBlobParameter)=#0#$ff);
PrintLn(String(BigInteger(-255).ToBlobParameter)=#$ff#$ff);
PrintLn(String(BigInteger(65280).ToBlobParameter)=#0#$ff#0);
PrintLn(String(BigInteger(-65280).ToBlobParameter)=#$ff#$ff#0);
PrintLn(String(BigInteger(49833).ToBlobParameter)=#$c2#$a9);`, "True\nTrue\nTrue\nTrue\nTrue\nTrue\nTrue\nTrue\n"},
		{"leading zeros", `PrintLn(BlobFieldToBigInteger('')); PrintLn(BlobFieldToBigInteger(#0));
PrintLn(BlobFieldToBigInteger(#$ff)); PrintLn(BlobFieldToBigInteger(#0#0#$ff));
PrintLn(BlobFieldToBigInteger(#$ff#0#0#$ff)); PrintLn(BlobFieldToBigInteger(#0#$ff#0));
PrintLn(BlobFieldToBigInteger(#$ff#$ff#0)); PrintLn(BlobFieldToBigInteger(#$c2#$a9));`, "0\n0\n0\n255\n-255\n65280\n-65280\n49833\n"},
	})
}
