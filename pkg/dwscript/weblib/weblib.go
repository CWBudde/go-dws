// Package weblib exposes the read-only, in-memory part of DWScript's
// System.Net unit. It provides no network, file or server access.
package weblib

import (
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Request holds the method and single-valued headers visible to the script.
// Header names are case insensitive. An absent header reads as an empty string.
type Request struct {
	Headers map[string]string
	Method  string
}

// Register installs WebRequest.Method and WebRequest.Header[name] on e.
// It takes a snapshot of request. Register a nil request to compile a
// program independently of a request. Reading either member on such an
// engine raises EHost. With an explicit policy, grant System.Net through
// [dwscript.Capabilities.HostUnits] on the executing engine.
func Register(e *dwscript.Engine, request *Request) error {
	var method string
	var headers map[string]string
	var missing error
	if request == nil {
		missing = errors.New("no web request configured")
	} else {
		method = request.Method
		headers = make(map[string]string, len(request.Headers))
		for name, value := range request.Headers {
			key := ident.Normalize(name)
			if _, ok := headers[key]; ok {
				return fmt.Errorf("duplicate request header %q", key)
			}
			headers[key] = value
		}
	}
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "System.Net", Implicit: true, Source: source,
		Bindings: map[string]any{
			"RequestMethod": func() (string, error) { return method, missing },
			"RequestHeader": func(name string) (string, error) { return headers[ident.Normalize(name)], missing },
		},
	})
}

const source = `unit System.Net;
interface
type WebRequest = class static
protected
  class function GetHeader(name: String): String; static;
public
  class function Method: String; static;
  class property Header[name: String]: String read GetHeader;
end;
implementation
function RequestMethod: String; external;
function RequestHeader(name: String): String; external;
class function WebRequest.Method: String;
begin Result:=RequestMethod(); end;
class function WebRequest.GetHeader(name: String): String;
begin Result:=RequestHeader(name); end;
end.`
