//go:build filterbrowser

package filtertest

import (
	"strings"
	"testing"
	"time"
)

func TestFilterBrowser(t *testing.T) {
	cases := []struct{ name, html, body, problem string }{
		{"no body", "<script>var x=2;</script>", "", ""},
		{"empty body", "<body></body>", "", ""},
		{"text", "<div>free   text<br>first</div><div style='display:none'>hidden</div>", "free text\nfirst", ""},
		{"write", `<script>document.write('hello<br>world<br>');</script>`, "hello\nworld\n", ""},
		{"snapshot", `<body>now<script>globalThis.leak=3;setTimeout(()=>document.body.innerText='later',0)</script>`, "now", ""},
		{"isolated", `<script>document.write(typeof leak)</script>`, "undefined", ""},
		{"page owns names", `<script>var __dwsObserve = 1; document.write(__dwsObserve)</script>`, "1", ""},
		{"script error", "<script>throw new Error('test failure')</script>", "", "test failure"},
		{"blocked", "<script src='https://invalid.example/test.js'></script>", "", "network"},
		{"limit", `<script>document.write('一'.repeat(360000))</script>`, "", "limit"},
		{"missing observation", "<textarea>", "", "observation"},
		{"timeout", "<script>for(;;){}</script>", "", "timeout"},
		{"after timeout", "<p>next</p>", "next", ""},
	}
	var pages []string
	for _, tc := range cases {
		pages = append(pages, tc.html)
	}
	got, err := observe(t.Context(), pages, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(cases) {
		t.Fatalf("got %d results for %d pages", len(got), len(cases))
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := got[i]
			if r.Body != tc.body || (tc.problem == "") != (r.Error == "") || !strings.Contains(r.Error, tc.problem) {
				t.Fatalf("got %.150q (error %.200q), want %q (problem %q)", r.Body, r.Error, tc.body, tc.problem)
			}
		})
	}
}

func TestFilterBrowserMissing(t *testing.T) {
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", t.TempDir())
	pages, err := observe(t.Context(), []string{"<body></body>"}, time.Second)
	if err == nil || !strings.Contains(err.Error(), "Chromium") || len(pages) != 0 {
		t.Errorf("missing browser: %v, %v", pages, err)
	}
}
