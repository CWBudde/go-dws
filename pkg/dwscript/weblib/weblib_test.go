package weblib_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/weblib"
)

func engine(t *testing.T) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"System.Net"}}))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func install(t *testing.T, req *weblib.Request) *dwscript.Engine {
	t.Helper()
	e := engine(t)
	if err := weblib.Register(e, req); err != nil {
		t.Fatal(err)
	}
	return e
}

const readRequest = `PrintLn(WebRequest.Method);
PrintLn(WebRequest.Header['Hello']);`

func TestWebLibRequest(t *testing.T) {
	req := &weblib.Request{Method: "GET", Headers: map[string]string{"HeLLo": "World", "Empty": ""}}
	e := install(t, req)
	req.Method = "PATCH"
	req.Headers["HeLLo"] = "replaced"
	req.Headers["Missing"] = "added"
	p, err := e.Compile(`uses System.Net;
PrintLn(WebRequest.Method()); PrintLn(WebRequest.Header['hello']);
PrintLn('['+WebRequest.Header['Empty']+']');
PrintLn('['+WebRequest.Header['Missing']+']');`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		r, err := e.Run(p)
		if err != nil || !r.Success || r.Output != "GET\nWorld\n[]\n[]\n" {
			t.Fatalf("%+v %v", r, err)
		}
	}
	for _, s := range []string{"WebRequest.Header['Hello']:='change';", "Print(RequestMethod());", "Print(WebRequest.GetHeader('Hello'));", "var x:=WebRequest.Create;"} {
		if _, err := e.Compile(s); err == nil {
			t.Errorf("compiled %q", s)
		}
	}
}

func TestWebLibMissingRequest(t *testing.T) {
	e := install(t, nil)
	for _, s := range []string{"WebRequest.Method", "WebRequest.Header['Missing']"} {
		r, err := e.Eval("try PrintLn(" + s + "); except on E:EHost do PrintLn(E.Message); end;")
		if err != nil || r.Output != "no web request configured\n" {
			t.Errorf("%s: %+v %v", s, r, err)
		}
	}
	r, err := e.Eval(readRequest)
	if err == nil || !strings.Contains(err.Error(), "no web request configured") || r == nil || r.Success || r.Output != "" {
		t.Errorf("missing request: %+v %v", r, err)
	}
}

func TestWebLibAtomic(t *testing.T) {
	e := engine(t)
	if err := weblib.Register(e, &weblib.Request{Headers: map[string]string{"Header": "A", "header": "B"}}); err == nil {
		t.Fatal("duplicate case-insensitive header")
	}
	if _, err := e.Compile(readRequest); err == nil {
		t.Fatal("uninstalled WebRequest visible")
	}
	if err := weblib.Register(e, &weblib.Request{Method: "GET"}); err != nil {
		t.Fatal(err)
	}
	if r, err := e.Eval(readRequest); err != nil || r.Output != "GET\n\n" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestWebLibConcurrent(t *testing.T) {
	compiler := install(t, nil)
	var owners [2]*dwscript.Engine
	var programs [2]*dwscript.Program
	requests := [2]weblib.Request{
		{Method: "GET", Headers: map[string]string{"Hello": "World"}},
		{Method: "POST", Headers: map[string]string{"Hello": "Other"}},
	}
	for i := range requests {
		owners[i] = install(t, &requests[i])
		p, err := compiler.Compile(readRequest)
		if err != nil {
			t.Fatal(err)
		}
		programs[i] = p
	}
	if r, err := engine(t).Run(programs[0]); err == nil || r != nil {
		t.Fatalf("missing library: %+v %v", r, err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for i, owner := range owners {
		go func() {
			<-start
			want := requests[i].Method + "\n" + requests[i].Headers["Hello"] + "\n"
			for range 8 {
				r, err := owner.Run(programs[i])
				if err != nil || !r.Success || r.Output != want {
					done <- fmt.Errorf("request %d: %+v %v, want %q", i, r, err, want)
					return
				}
			}
			done <- nil
		}()
	}
	close(start)
	for range owners {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
