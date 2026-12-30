//go:build filterbrowser

package filtertest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// A missing observation, including a failed worker, cannot pass an empty
// expectation. The page script must report either Body or Error.
type observation struct {
	Body    string
	Settled string
	Error   string
}

func observe(parent context.Context, pages []string, timeout time.Duration) ([]observation, error) {
	return observePages(parent, pages, timeout, false)
}

func observePages(parent context.Context, pages []string, timeout time.Duration, settled bool) ([]observation, error) {
	if timeout < time.Millisecond || len(pages) == 0 {
		return nil, errors.New("expected pages and a positive Chromium timeout")
	}
	input, err := json.Marshal(struct {
		Pages   []string
		Millis  int64
		Settled bool
	}{pages, timeout.Milliseconds(), settled})
	if err != nil {
		return nil, err
	}
	// Bound startup and shutdown as well as a renderer that never responds.
	ctx, cancel := context.WithTimeout(parent, 20*time.Second+time.Duration(len(pages))*timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "browser.cjs")
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("Chromium: %w", ctx.Err())
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("Chromium: %w: %.2000s", err, exit.Stderr)
		}
		return nil, fmt.Errorf("Chromium: %w", err)
	}
	return decodeObservations(out, len(pages), settled)
}

func decodeObservations(out []byte, count int, settled bool) ([]observation, error) {
	var results []struct {
		Body    *string
		Settled *string
		Error   string
	}
	if err := json.Unmarshal(out, &results); err != nil {
		return nil, fmt.Errorf("Chromium response: %w", err)
	}
	if len(results) != count {
		return nil, fmt.Errorf("Chromium returned %d results for %d pages", len(results), count)
	}
	got := make([]observation, len(results))
	for i, r := range results {
		switch {
		case r.Body != nil && r.Error == "" && (r.Settled != nil) == settled:
			got[i].Body = *r.Body
			if settled {
				got[i].Settled = *r.Settled
			}
		case r.Body == nil && r.Settled == nil && r.Error != "":
			got[i].Error = r.Error
		default:
			return nil, fmt.Errorf("invalid Chromium observation for page %d", i)
		}
	}
	return got, nil
}
