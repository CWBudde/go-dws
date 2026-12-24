package dwscript

import (
	"fmt"
	"io"
	"sync"
	"testing"
)

func TestEngineEval_OutputIsolation(t *testing.T) {
	for _, tc := range []struct {
		output  io.Writer
		name    string
		workers int
	}{
		{nil, "serial", 1},
		{io.Discard, "concurrent_discard", 4},
		{nil, "concurrent_capture", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := New(WithOutput(tc.output))
			if err != nil {
				t.Fatal(err)
			}

			start := make(chan struct{})
			var wg sync.WaitGroup
			wg.Add(tc.workers)
			for worker := range tc.workers {
				go func() {
					defer wg.Done()
					<-start
					for run := range 10 {
						marker := fmt.Sprintf("worker-%d-run-%d", worker, run)
						want := Result{Success: true}
						if tc.output == nil {
							want.Output = marker + "\n"
						}
						got, err := engine.Eval("PrintLn('" + marker + "');")
						if err != nil {
							t.Errorf("%s: Eval failed: %v", marker, err)
						} else if got == nil || *got != want {
							t.Errorf("%s: Eval = %+v, want %+v", marker, got, want)
						}
					}
				}()
			}
			close(start)
			wg.Wait()
		})
	}
}
