// Package stringlib emits JavaScript expressions for DWScript string builtins.
package stringlib

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed runtime.js
var runtimeJS string

// Runtime returns the JavaScript string helpers for the generated module.
func Runtime() string { return runtimeJS }

type signature struct {
	helper     string
	params     []ir.Type
	result     ir.Type
	positioned bool
}

var calls = signatures()

// The helper names are fixed by the backend. A declaration's name is used
// only for lookup, never interpolated into the emitted source.
func signatures() map[string][]signature {
	const s, i, b, f, v = ir.String, ir.Int, ir.Bool, ir.Float, ir.Variant
	table := make(map[string][]signature)
	register := func(names string, entry signature) {
		for name := range strings.FieldsSeq(names) {
			table[name] = append(table[name], entry)
		}
	}
	add := func(names, helper string, result ir.Type, params ...ir.Type) {
		register(names, signature{helper: "$str" + helper, params: params, result: result})
	}
	checked := func(names, helper string, result ir.Type, params ...ir.Type) {
		register(names, signature{helper: "$str" + helper, params: params, result: result, positioned: true})
	}

	add("uppercase ansiuppercase asciiuppercase", "Upper", s, s)
	add("lowercase ansilowercase asciilowercase", "Lower", s, s)
	add("trim", "Trim", s, s)
	add("trim", "Trim", s, s, i, i)
	add("trimleft", "TrimLeft", s, s)
	add("trimleft", "TrimLeft", s, s, i)
	add("trimright", "TrimRight", s, s)
	add("trimright", "TrimRight", s, s, i)
	add("substr midstr", "Slice", s, s, i)
	add("substr midstr", "Slice", s, s, i, i)
	add("substring", "Substring", s, s, i, i)
	add("leftstr", "Left", s, s, i)
	add("rightstr", "Right", s, s, i)
	add("charat", "CharAt", s, s, i)
	add("strbeginswith", "BeginsWith", b, s, s)
	add("strendswith", "EndsWith", b, s, s)
	add("strcontains", "Contains", b, s, s)
	add("pos", "Pos", i, s, s)
	add("pos posex", "Pos", i, s, s, i)
	add("revpos", "RevPos", i, s, s)
	add("strfind", "Find", i, s, s)
	add("strfind", "Find", i, s, s, i)
	add("strbefore", "Before", s, s, s)
	add("strbeforelast", "BeforeLast", s, s, s)
	add("strafter", "After", s, s, s)
	add("strafterlast", "AfterLast", s, s, s)
	add("strbetween", "Between", s, s, s, s)
	add("isdelimiter", "IsDelimiter", b, s, s, i)
	add("lastdelimiter", "LastDelimiter", i, s, s)
	add("finddelimiter", "FindDelimiter", i, s, s)
	add("finddelimiter", "FindDelimiter", i, s, s, i)
	checked("padleft", "PadLeft", s, s, i)
	checked("padleft", "PadLeft", s, s, i, s)
	checked("padright", "PadRight", s, s, i)
	checked("padright", "PadRight", s, s, i, s)
	add("strdeleteleft deleteleft", "DeleteLeft", s, s, i)
	add("strdeleteright deleteright", "DeleteRight", s, s, i)
	add("string.delete", "Delete", s, s, i, i)
	add("string.insert", "Insert", s, s, s, i)
	checked("string.setlength", "SetLength", s, s, i)
	checked("strreplace stringreplace", "Replace", s, s, s, s)
	checked("strreplace stringreplace", "Replace", s, s, s, s, i)
	add("reversestring", "Reverse", s, s)
	add("quotedstr", "Quote", s, s)
	add("quotedstr", "Quote", s, s, s)
	checked("stringofstring dupestring", "Repeat", s, s, i)
	checked("stringofchar", "RepeatChar", s, s, i)
	add("stripaccents", "StripAccents", s, s)
	add("normalizestring normalize", "Normalize", s, s)
	add("normalizestring normalize", "Normalize", s, s, s)
	add("sametext", "SameText", b, s, s)
	add("comparetext ansicomparetext", "CompareText", i, s, s)
	add("comparestr ansicomparestr", "Compare", i, s, s)
	add("comparelocalestr", "CompareLocale", i, s, s)
	add("comparelocalestr", "CompareLocale", i, s, s, s)
	add("comparelocalestr", "CompareLocale", i, s, s, s, b)
	add("strmatches", "Matches", b, s, s)
	add("strisascii", "IsASCII", b, s)

	checked("inttostr", "IntToStr", s, i, i)
	checked("inttohex", "Hex", s, i)
	checked("inttohex", "Hex", s, i, i)
	checked("inttobin", "Bin", s, i)
	checked("inttobin", "Bin", s, i, i)
	add("bytesizetostr", "ByteSize", s, i)
	checked("strtoint", "ToInt", i, s)
	checked("strtoint", "ToInt", i, s, i)
	checked("strtointdef", "ToIntDef", i, s, i)
	checked("strtointdef", "ToIntDef", i, s, i, i)
	checked("hextoint", "HexToInt", i, s)
	add("strtofloat", "ToFloat", f, s)
	add("strtofloatdef", "ToFloatDef", f, s, f)
	add("strtobool", "ToBool", b, s)
	add("strtobooldef", "ToBool", b, s, b)
	add("vartofloatdef", "VarToFloatDef", f, v, f)
	add("strtohtml", "HTML", s, s)
	add("strtohtmlattribute", "HTMLAttribute", s, s)
	add("strtocsstext", "CSS", s, s)
	add("strtojson", "JSON", s, s)
	checked("strtoxml", "XML", s, s)
	checked("strtoxml", "XML", s, s, i)
	return table
}

func (sig signature) matches(fn *ir.Function) bool {
	if fn.Return != sig.result || len(fn.Params) != len(sig.params) {
		return false
	}
	for i, typ := range sig.params {
		if fn.Params[i] == nil || fn.Params[i].Type != typ {
			return false
		}
	}
	return true
}

// Call emits an expression for a supported builtin signature. The arguments
// are JavaScript references to already evaluated SSA operands in call order.
func Call(fn *ir.Function, args []string, pos token.Position) (string, bool) {
	if fn == nil || !fn.Builtin || len(args) != len(fn.Params) {
		return "", false
	}
	for _, sig := range calls[ident.Normalize(fn.Name)] {
		if sig.matches(fn) {
			prefix := ""
			if sig.positioned {
				prefix = fmt.Sprintf("%d, %d, ", pos.Line, pos.Column)
			}
			return sig.helper + "(" + prefix + strings.Join(args, ", ") + ")", true
		}
	}
	return "", false
}
