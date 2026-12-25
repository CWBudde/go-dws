// Package jsexec runs emitted JavaScript in Node.js for backend tests.
package jsexec

import (
	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/testutil/nodeexec"
)

// Target compiles DWScript to JavaScript for execution in Node.js.
func Target() backend.Target {
	return nodeexec.Target("js", js.Emit)
}
