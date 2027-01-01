package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/weblib"
)

func TestWebRequest(t *testing.T) {
	d := fixture(t, "WebLib/webrequest")
	if row := runWebRequest(d); row.state != matched {
		t.Fatal(row)
	}
}

func runWebRequest(d driver) result {
	e, err := offline([]string{"System.Net"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	request := &weblib.Request{Method: "GET", Headers: map[string]string{"Hello": "World"}}
	if err := weblib.Register(e, request); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}
