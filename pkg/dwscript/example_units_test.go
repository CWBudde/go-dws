//go:build !js

package dwscript_test

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// The native compiler may read units under dir. Scripts have no runtime
// file grants, and the executing engine needs no source directory.
func ExampleWithCapabilities_sourceRoots() {
	dir, err := os.MkdirTemp("", "dwscript-units-*")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)
	const unit = "unit Numbers; interface const Answer = 42; implementation end."
	if err := os.WriteFile(filepath.Join(dir, "Numbers.pas"), []byte(unit), 0600); err != nil {
		fmt.Println(err)
		return
	}

	compiler, err := dwscript.New(dwscript.WithCapabilities(dwscript.Capabilities{
		SourceRoots: []string{dir},
	}))
	if err != nil {
		fmt.Println(err)
		return
	}
	program, err := compiler.Compile("uses Numbers; Print(Numbers.Answer);")
	if err != nil {
		fmt.Println(err)
		return
	}

	runner, err := dwscript.New(
		dwscript.WithCapabilities(dwscript.Capabilities{}),
		dwscript.WithOutput(nil),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	result, err := runner.Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Output)
	// Output: 42
}
