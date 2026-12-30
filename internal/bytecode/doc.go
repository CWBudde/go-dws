// Package bytecode implements the experimental register VM for verified
// DWScript SSA. Compile and ReadProgram produce immutable programs that
// execute with fresh state on each call. DWC 2.0 files carry instructions,
// types and source positions and can run without the original source.
//
// Verification checks the program structure and builtin signatures.
// Execution uses the host's granted services and requires trusted input.
package bytecode
