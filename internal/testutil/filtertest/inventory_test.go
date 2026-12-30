package filtertest

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// Also pin the names. Removing a driver together with its expectation or
// accidentally swapping a support unit into the inventory must fail CI.
const htmlNames = "bigblock chinese empty eval simple stuffed stuffed_unix tight variables xml_header"
const jsNames = `
anonymous_class anonymous_procs anonymous_record array_cast asm_blocks asm_curly_block
asm_fields asm_hello asm_ternary asm_var_param async_await auto_init_class_array callback
closure_anonymous closure_method closure_simple connector connector_func_ptr_param
defined dom_test exception external_cast external_class external_class_array_field
external_class_autofield external_class_constructor external_class_method external_class_named
external_classvariable external_function_property external_property_fields external_property_sugar
external_root_class external_root_class_constructor external_subclass external_variable
for_in for_in2 hint local_var_param_boxing neg_constant publish_properties1 two_blocks
two_blocks2 type_alias typeof uses_hello variant_array variant_array2 variant_assign
variant_chains variant_method variant_null variant_proc variant_record variant_subarray wrap_js_except`
const failNames = "external_already_defined external_class_create external_function_property external_overload external_property_fields_err"

const root = "../../../testdata/fixtures/"

func inventory(t *testing.T, suite, names string) []driver {
	t.Helper()
	got, err := discover(os.DirFS(root+suite), suite)
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, d := range got {
		have = append(have, d.name)
	}
	if want := strings.Fields(names); !slices.Equal(have, want) {
		t.Fatalf("%s driver list changed\ngot %q\nwant %q", suite, have, want)
	}
	return got
}

func TestFilterInventory(t *testing.T) {
	for _, tc := range []struct {
		suite, names string
		count        int
	}{
		{"HTMLFilterScripts", htmlNames, 10}, {"JSFilterScripts", jsNames, 57}, {"JSFilterScriptsFail", failNames, 5},
	} {
		got := inventory(t, tc.suite, tc.names)
		if len(got) != tc.count {
			t.Errorf("%s: got %d drivers, want %d", tc.suite, len(got), tc.count)
		}
		for _, d := range got {
			if empty := d.name == "empty" || d.name == "external_already_defined"; (d.want == "") != empty {
				t.Errorf("%s: expected empty=%v", d.name, empty)
			}
		}
	}
}

func TestFilterPairs(t *testing.T) {
	for _, tc := range []struct{ name, files, problem string }{
		{"empty", "Hello.pas", "no drivers"},
		{"missing source", "test.txt", "missing driver"},
		{"missing expectation", "test.dws", "missing expectation"},
		{"duplicate driver", "a.dws A.dws a.txt", "duplicate"},
		{"duplicate expectation", "a.dws a.txt A.TXT", "duplicate"},
		{"wrong stem", "a.dws A.txt", "missing"},
		{"empty expectation", "Hello.pas a.dws a.txt", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{}
			for _, name := range strings.Fields(tc.files) {
				files[name] = &fstest.MapFile{}
			}
			got, err := discover(files, "JSFilterScriptsFail")
			if tc.problem != "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) {
					t.Fatalf("got %v, want %q", err, tc.problem)
				}
			} else if err != nil || len(got) != 1 || got[0].want != "" {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestFilterLineEndings(t *testing.T) {
	for _, tc := range []struct{ suite, want, last string }{
		{"HTMLFilterScripts", "x\r\n\r\ny \r\n", "ab\r\n"},
		{"JSFilterScripts", "x\n\ny \n", "ab\n"},
		{"JSFilterScriptsFail", "x\n\ny \n", "ab\n"},
	} {
		files := fstest.MapFS{
			"a.dws": {Data: []byte("\xef\xbb\xbf中\r\n\n\rb")},
			"a.txt": {Data: []byte("\xff\xfex\x00\r\x00\n\x00\r\x00y\x00 \x00\n\x00")},
			"b.dws": {Data: []byte("ab")},
			"b.txt": {Data: []byte("ab")},
		}
		got, err := discover(files, tc.suite)
		if err != nil {
			t.Fatal(err)
		}
		if got[0].source != "中\r\n\r\n\r\nb\r\n" || got[0].want != tc.want || got[1].source != "ab\r\n" || got[1].want != tc.last {
			t.Errorf("%s: wrong decoding/termination: %+q", tc.suite, got)
		}
	}
}

func TestFilterCompare(t *testing.T) {
	prefix := strings.Repeat("x", 10000) + "\r\n"
	d := driver{name: "bigblock", want: prefix + " <td> "}
	if err := d.compare("HTML", d.want, nil); err != nil {
		t.Fatal(err)
	}
	err := d.compare("HTML", prefix+" <td>", nil)
	if err == nil || len(err.Error()) > 400 || !strings.Contains(err.Error(), "bigblock: HTML") || !strings.Contains(err.Error(), "line 2, column 6") || !strings.Contains(err.Error(), " <td> ") {
		t.Errorf("wrong diff: %v", err)
	}
	if err := d.compare("compile", "", fs.ErrNotExist); err == nil || !strings.Contains(err.Error(), "bigblock: compile: file does not exist") {
		t.Errorf("lost first error: %v", err)
	}
}

func TestFilterUnicodeDiff(t *testing.T) {
	d := driver{name: "chinese", want: "测试"}
	err := d.compare("HTML", "测诘", nil)
	if err == nil || !strings.Contains(err.Error(), "line 1, column 2") {
		t.Fatalf("expected character column: %v", err)
	}
}
