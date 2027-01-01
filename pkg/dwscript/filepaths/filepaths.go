// Package filepaths exposes the stateless DWScript path functions.
// They preserve input spelling on every OS and never access host files.
package filepaths

import (
	"strings"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Register installs System.FilePaths as an implicit unit. Under an explicit
// policy, grant System.FilePaths in Capabilities.HostUnits. The unit needs
// neither ReadFiles nor WriteFiles.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "System.FilePaths", Implicit: true, Source: source,
		Bindings: map[string]any{
			"ExtractFilePath": func(s string) string { return s[:nameStart(s)] },
			"ExtractFileName": func(s string) string { return s[nameStart(s):] },
			"ExtractFileExt":  func(s string) string { return s[extStart(s):] },
			"ChangeFileExt":   func(s, ext string) string { return s[:extStart(s)] + ext },
		},
	})
}

const source = `unit System.FilePaths;
interface
function ExtractFilePath(pathName: String): String; external;
function ExtractFileName(pathName: String): String; external;
function ExtractFileExt(pathName: String): String; external;
function ChangeFileExt(fileName, ext: String): String; external;
implementation
end.`

// The drive separator also splits a drive-relative name such as C:file.
func nameStart(s string) int { return strings.LastIndexAny(s, `\/:`) + 1 }

// Dots in a directory cannot supply the extension of the last component.
func extStart(s string) int {
	i := strings.LastIndexAny(s, `\/:.`)
	if i >= 0 && s[i] == '.' {
		return i
	}
	return len(s)
}
