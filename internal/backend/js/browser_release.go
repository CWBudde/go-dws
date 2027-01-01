package js

import "github.com/evanw/esbuild/pkg/api"

// BrowserOptions controls independent transformations on a single page
// program. The zero value emits the ordinary, readable JavaScript.
type BrowserOptions struct {
	Optimize  bool
	SmartLink bool
	Obfuscate bool
}

// Link the generated body before wrapping it. The final return keeps the
// entry routine live. Both page accessors and the generator's cross-tag
// binding stay outside this scope. All sections share one symbol graph,
// including callbacks bound by inline JavaScript and class dispatch tables.
// Rename only after wrapping. The outer accessor expressions are then
// free references to page variables, while the routines are private.
func (o BrowserOptions) transform(body string, rename bool) (string, error) {
	return Options{
		Optimize: o.Optimize && !rename, SmartLink: o.SmartLink && !rename,
		Obfuscate: rename, OptimizeForSize: o.Optimize,
	}.transform(body, api.PlatformBrowser)
}
