package ziplib_test

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/ziplib"
)

func engine(t *testing.T, grant bool) *dwscript.Engine {
	t.Helper()
	var policy dwscript.Capabilities
	if grant {
		policy.HostUnits = []string{"system.zip"}
	}
	e, err := dwscript.New(dwscript.WithCapabilities(policy), dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err = ziplib.Register(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestZipOperations(t *testing.T) {
	e := engine(t, true)
	for _, tc := range []struct{ name, source, want string }{
		{"flush", `var c:=TDeflateCompressor.Create;
 c.WriteData('hi'); PrintLn(c.SizeIn); var s:=c.Flush;
 PrintLn(c.Flush=s); PrintLn(s.Length=c.SizeOut);
 try c.WriteData('x'); except on e:EHost do Print(e.Message); end;`, "2\nTrue\nTrue\nCompressor already flushed"},
		{"large", `var c:=new TDeflateCompressor(1); c.WriteData('hello');
 c.WriteData(StringOfString('A',100000)); PrintLn(c.SizeIn); var data:=c.Flush;
 Print(c.SizeOut=data.Length);`, "100005\nTrue"},
		{"binary", `var w:=TZipWriter.CreateInMemory;
 w.AddData(#0#127#128#255,7,'démo\raw'); w.AddData('',0,'empty');
 var r:=TZipReader.FromData(w.CloseInMemory);
 PrintLn(r.IndexOf('missing')); PrintLn(r.IndexOf('démo/raw')); PrintLn(r.GetName(0));
 PrintLn(r.Data[0]=#0#127#128#255); PrintLn(r.Data[1]='');
 Print(r.FullSize[0]);`, "-1\n0\ndémo/raw\nTrue\nTrue\n4"},
		{"directory", `var w:=TZipWriter.CreateInMemory;
 try w.AddData('a',1,'bad/'); except on e:EHost do Print('caught'); end;
 w.AddData('',0,'dir/'); w.AddData('',7,'dir/empty');
 var r:=TZipReader.FromData(w.CloseInMemory); Print(r.Names[0]); Print(r.Data[0]=r.Data[1]);`, "caughtdir/True"},
		{"empty", `var w:=TZipWriter.CreateInMemory;
 var s:=w.CloseInMemory; PrintLn(s.Length); var r:=TZipReader.FromData(s); Print(r.Count);`, "22\n0"},
		{"close", `var w:=TZipWriter.CreateInMemory;
 var r:=TZipReader.FromData(w.CloseInMemory);
 try w.CloseInMemory; except on e:EHost do Print('w'); end;
 try w.AddData('',0,'a'); except on e:EHost do Print('a'); end;
 r.Close; try r.Close; except on e:EHost do Print('r'); end;
 try Print(r.Count); except on e:EHost do Print('c'); end;
 var w2:=TZipWriter.CreateInMemory; w2.Close;
 try w2.Close; except on e:EHost do Print('2'); end;`, "warc2"},
		{"errors", `try var c:=new TDeflateCompressor(4294967297); except on e:EHost do Print('c'); end;
 var w:=TZipWriter.CreateInMemory;
 try w.AddData('',-2,'bad'); except on e:EHost do Print('w'); end;
 w.AddData('a',0,'x');
 var r:=TZipReader.FromData(w.CloseInMemory);
 try Print(r.Data[-1]); except on e:EHost do Print('d'); end;
 try Print(r.Names[4294967296]); except on e:EHost do Print('n'); end;
 try var z:=TZipReader.FromData('not a zip'); except on e:EHost do Print('z'); end;
 Print(r.Count);`, "cwdnz1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := e.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				r, err := e.Run(p)
				if err != nil || r.Output != tc.want {
					t.Fatalf("run %d: %+v, %v, want %q", i+1, r, err, tc.want)
				}
			}
		})
	}
}

func TestZipGrantAndWireFormat(t *testing.T) {
	compiler := engine(t, false)
	p, err := compiler.Compile(`uses System.Zip;
 var w:=TZipWriter.CreateInMemory;
 w.AddData(StringOfString('hello',10),1,'hello.txt'); w.AddData('',0,'empty.bin');
 Print(w.CloseInMemory);`)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := compiler.Run(p); err == nil || !strings.Contains(err.Error(), "System.Zip") || r != nil && r.Output != "" {
		t.Fatalf("denied: %+v, %v", r, err)
	}
	var first string
	for i := range 2 {
		out, err := engine(t, true).Run(p)
		if err != nil {
			t.Fatal(err)
		}
		if i != 0 && first != out.Output {
			t.Fatal("archive changed across engines")
		}
		first = out.Output
	}
	data := encoding.ScriptStringToBytes(first)
	if len(data) != 220 {
		t.Fatalf("size %d", len(data))
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 2 {
		t.Fatalf("archive: %+v, %v", z, err)
	}
	assertEntry(t, z.File[0], "hello.txt", strings.Repeat("hello", 10), zip.Deflate, 0x8db41c1a, []byte{0xcb, 0x48, 0xcd, 0xc9, 0xc9, 0xcf, 0x20, 0x85, 0, 0})
	assertEntry(t, z.File[1], "empty.bin", "", zip.Store, 0, nil)
}

func assertEntry(t *testing.T, f *zip.File, name, body string, method uint16, crc uint32, want []byte) {
	t.Helper()
	if f.Name != name || f.Method != method || f.CRC32 != crc || f.UncompressedSize64 != uint64(len(body)) || f.CompressedSize64 != uint64(len(want)) || f.Flags != 0x800 {
		t.Errorf("header %s: %+v", name, f.FileHeader)
	}
	raw, err := f.OpenRaw()
	if err != nil {
		t.Fatal(err)
	}
	packed, err := io.ReadAll(raw)
	if err != nil || !bytes.Equal(packed, want) {
		t.Errorf("raw %X, %v", packed, err)
	}
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if closeErr := r.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if err != nil || string(data) != body {
		t.Errorf("body %q, %v", data, err)
	}
}

func TestZipNoFileOperations(t *testing.T) {
	compiler := engine(t, true)
	for _, source := range []string{"TZipWriter.Create('file');", "TZipReader.Create('file');", "TZipWriter.CreateInMemory.AddFile('file');", "TZipReader.FromData('').Unzip(0,'file');"} {
		if _, err := compiler.Compile(source); err == nil {
			t.Errorf("compiled %s", source)
		}
	}
}

func TestZipDeflateExtent(t *testing.T) {
	const source = `var w:=TZipWriter.CreateInMemory; w.AddData('abc',1,'x');
 var data:=w.CloseInMemory;
 var i:=Pos('PK'#1#2,data)+20;
 PrintLn(Ord(data[i]));
 `
	for _, tc := range []struct{ name, edit, want string }{
		{"control", "", "5\nabc"},
		{"directory only", "data[i]:=#6;", "5\ninvalid"},
		{"both headers", "data[i]:=#6; data[19]:=#6;", "5\ninvalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := engine(t, true).Eval(source + tc.edit + `
  try
   var r:=TZipReader.FromData(data); Print(r.Data[0]);
  except on e:EHost do Print('invalid'); end;`)
			if err != nil || r.Output != tc.want {
				t.Fatalf("%+v, %v, want %q", r, err, tc.want)
			}
		})
	}
}
