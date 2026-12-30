package filtertest

import (
	"strings"
	"testing"
)

func TestJSFilterOutput(t *testing.T) {
	html, err := render(driver{name: "page", source: `<script>/*start*/<%pas2js PrintLn('</script>'); %>/*end*/</script>`})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "process.") || strings.Count(html, "</script>") != 1 || !strings.HasPrefix(html, "<script>/*start*/") || !strings.HasSuffix(html, "/*end*/</script>") {
		t.Fatal("wrong script boundaries or Node host in browser output")
	}
}
