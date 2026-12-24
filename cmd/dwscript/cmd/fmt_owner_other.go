//go:build !unix

package cmd

import "os"

// copyOwner does nothing on platforms without Unix file ownership.
func copyOwner(*os.File, os.FileInfo) error {
	return nil
}
