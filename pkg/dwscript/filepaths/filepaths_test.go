package filepaths_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/filepaths"
)

func engine(t *testing.T, grant bool) *dwscript.Engine {
	t.Helper()
	var caps dwscript.Capabilities
	if grant {
		caps.HostUnits = []string{"system.filepaths"}
	}
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(caps))
	if err != nil {
		t.Fatal(err)
	}
	if err = filepaths.Register(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestPathOperations(t *testing.T) {
	e := engine(t, true)
	for _, tc := range []struct{ path, dir, name, ext, changed string }{
		{"", "", "", "", ".new"},
		{`C:afile.txt`, "C:", "afile.txt", ".txt", "C:afile.new"},
		{`C:\`, `C:\`, "", "", `C:\.new`},
		{`\\server\share.name\archive.tar.gz`, `\\server\share.name\`, "archive.tar.gz", ".gz", `\\server\share.name\archive.tar.new`},
		{`\\server\share.name\`, `\\server\share.name\`, "", "", `\\server\share.name\.new`},
		{`D:\one.two/é\f`, `D:\one.two/é\`, "f", "", `D:\one.two/é\f.new`},
		{"/tmp/dir/", "/tmp/dir/", "", "", "/tmp/dir/.new"},
		{"../a/.profile", "../a/", ".profile", ".profile", "../a/.new"},
		{"foo.", "", "foo.", ".", "foo.new"},
		{"no_ext", "", "no_ext", "", "no_ext.new"},
		{"a//b/../c", "a//b/../", "c", "", "a//b/../c.new"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			src := fmt.Sprintf(`var s:='%s'; PrintLn(ExtractFilePath(s)); PrintLn(ExtractFileName(s));
 PrintLn(ExtractFileExt(s)); Print(ChangeFileExt(s,'.new'));`, tc.path)
			r, err := e.Eval(src)
			want := strings.Join([]string{tc.dir, tc.name, tc.ext, tc.changed}, "\n")
			if err != nil || r.Output != want {
				t.Fatalf("%+v, %v, want %q", r, err, want)
			}
		})
	}
}

func TestPathGrant(t *testing.T) {
	compiler := engine(t, false)
	p, err := compiler.Compile(`uses System.FilePaths;
 Print('go '); Print(ChangeFileExt('x.y','z'));`)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := compiler.Run(p); err == nil || !strings.Contains(err.Error(), "System.FilePaths") || r != nil && r.Output != "" {
		t.Fatalf("denied: %+v, %v", r, err)
	}
	for range 2 {
		if r, err := engine(t, true).Run(p); err != nil || r.Output != "go xz" {
			t.Fatalf("allowed: %+v, %v", r, err)
		}
	}
	for _, s := range []string{"Print(ExpandFileName('a'));", "Print(FileSize('a'));", "RenameFile('a','b');", "ChangeFileExt('a');"} {
		if _, err := compiler.Compile(s); err == nil {
			t.Errorf("compiled %s", s)
		}
	}
}
