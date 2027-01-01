package hosttest

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Names are pinned independently of directory discovery. Every .pas must
// have one role, including siblings needing services outside this comparison.
type suite struct {
	folder, setup, units, services, silent string
	drivers, excluded, factory             []string
	phase                                  int
}

var manifest = []suite{
	{phase: 21, folder: "External", setup: "UExternalFunctionTests.pas", units: "Helper", services: "typed external routines", drivers: []string{"simple"}, silent: "simple"},
	{phase: 21, folder: "DelegateLib", setup: "DelegateTestLibModule.pas DelegateTestLibModule.dfm", units: "Test.Delegate", services: "script callbacks",
		drivers: []string{"compact method delegate factory", "delegate calling factory", "delegate", "eventL0", "eventL1", "eventL2",
			"funcptr delphi funcptr", "method delegate calling factory autofree", "method delegate calling factory manual free",
			"method delegate", "method funcptr delphi funcptr", "method script delphi script", "script delphi script"},
		factory: []string{"delegate calling factory", "method delegate calling factory autofree", "method delegate calling factory manual free", "method delegate"}},
	{phase: 21, folder: "WebLib", setup: "UdwsWebLibModuleTest.pas", units: "System.Net, JSON", services: "in-memory GET, Hello=World", drivers: []string{"webrequest"}, excluded: []string{"gethostbyaddr", "gethostbyname"}},
	{phase: 22, folder: "ClassesLib", setup: "UdwsClassesTests.pas", units: "Classes, System.Zip", services: "memory only",
		drivers: strings.Fields("TList TStringBuilder TStrings TStrings2 TStrings_in TStrings_names TStrings_objects contained deflate_compressor inference subclass1 zip_in_memory")},
	{phase: 22, folder: "IniFileLib", setup: "UdwsIniFileTests.pas", units: "System.IniFiles", services: "memory only", drivers: []string{"erase_delete", "memory"}},
	{phase: 22, folder: "FunctionsFile", setup: "UdwsFunctionsTests.pas", units: "System.FilePaths", services: "pure paths (dwsFileFunctions)", drivers: []string{"changefileext", "extract"},
		excluded: strings.Fields("enum expand fileopen fileread fileseek filesize filetime flush locked read_write_binary readlines rename_copy subdir")},
	{phase: 23, folder: "FunctionsRTTI", setup: "UdwsFunctionsTests.pas", units: "System.RTTI", services: "script metadata only (dwsRTTIFunctions)",
		drivers: strings.Fields("class_attribs field_enum method_call method_enum property_enum property_event")},
	{phase: 24, folder: "FunctionsMathComplex", setup: "UdwsFunctionsTests.pas", units: "System.MathComplex", services: "arithmetic (dwsMathComplexFunctions)", drivers: strings.Fields("abs basic div exp mult neg")},
	{phase: 24, folder: "FunctionsMath3D", setup: "UdwsFunctionsTests.pas", units: "System.Math3D", services: "arithmetic (dwsMath3DFunctions)", drivers: []string{"basic", "death_star"}},
	{phase: 24, folder: "BigInteger", setup: "UBigIntegerTests.pas", units: "dwsBigIntegerFunctions.GMP (internal)", services: "arithmetic, local random state",
		drivers: strings.Fields("basic_add basic_mul_mod bitlength bitset bittest blob blob_format blob_format2 float_cast isprime modinv modpow negate popcnt rabin_miller random")},
	{phase: 25, folder: "LinqJSON", setup: "ULinqJsonTests.pas", units: "JSON, TLinqJsonExtension", services: "in-memory queries", drivers: strings.Fields("base group into order select where")},
	{phase: 26, folder: "TimeSeriesLib", setup: "UdwsTimeSeriesTests.pas", units: "System.Data.TimeSeries, JSON", services: "in-memory sequences, local random state", drivers: strings.Fields("basic_unnamed nans next ranges rounding")},
	{phase: 26, folder: "TabularLib", setup: "UdwsTabularTests.pas", units: "System.Data.Tabular, System.Data", services: "in-memory columns only", drivers: []string{"newcolumns_compute"},
		excluded: strings.Fields("basic_batch basic_cmp_jit basic_cmp_nojit basic_columns basic_manyops basic_ops_jit basic_ops_nojit dup evaluate_columns lookup_stress lookupfield numfield_default numfielddef_stress round_floor_ceil smape")},
}

type driver struct {
	name, setup, units, services    string
	source, expected, want, support string
	phase                           int
}

func read(dir fs.FS, name string) (string, error) {
	b, err := fs.ReadFile(dir, name)
	if err != nil {
		return "", err
	}
	s, err := encoding.DecodeBytes(b)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return s, nil
}

func inventory(dir fs.FS, suites []suite) ([]driver, error) {
	var drivers []driver
	folders := map[string]bool{}
	for _, s := range suites {
		key := ident.Normalize(s.folder)
		if folders[key] {
			return nil, fmt.Errorf("duplicate suite %s", s.folder)
		}
		folders[key] = true
		if err := s.checkFiles(dir); err != nil {
			return nil, err
		}
		for _, setup := range strings.Fields(s.setup) {
			if _, err := read(dir, setup); err != nil {
				return nil, err
			}
		}
		for _, name := range s.drivers {
			d, err := s.load(dir, name)
			if err != nil {
				return nil, err
			}
			drivers = append(drivers, d)
		}
	}
	return drivers, nil
}

func (s suite) checkFiles(dir fs.FS) error {
	entries, err := fs.ReadDir(dir, s.folder)
	if err != nil {
		return err
	}
	var files []string
	seen := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !ident.Contains([]string{".pas", ".txt"}, path.Ext(name)) {
			continue
		}
		key := ident.Normalize(name)
		if seen[key] {
			return fmt.Errorf("%s: duplicate file %s", s.folder, name)
		}
		seen[key] = true
		if s.silent != "" && ident.Equal(name, s.silent+".txt") {
			return fmt.Errorf("unexpected %s/%s for silent driver", s.folder, name)
		}
		if ident.Equal(path.Ext(name), ".pas") {
			files = append(files, name)
		}
	}
	stems := slices.Concat(s.drivers, s.excluded)
	if len(s.factory) > 0 {
		stems = append(stems, "factory")
	}
	expected := map[string]bool{}
	for _, name := range stems {
		file := name + ".pas"
		key := ident.Normalize(file)
		if expected[key] {
			return fmt.Errorf("%s: duplicate name %s", s.folder, file)
		}
		expected[key] = true
		if !slices.Contains(files, file) {
			return fmt.Errorf("%s: missing %s", s.folder, file)
		}
	}
	for _, file := range files {
		if !expected[ident.Normalize(file)] {
			return fmt.Errorf("%s: unreported %s", s.folder, file)
		}
	}
	return nil
}

func (s suite) load(dir fs.FS, name string) (driver, error) {
	d := driver{name: s.folder + "/" + name, phase: s.phase, setup: s.setup, units: s.units, services: s.services}
	var err error
	d.source, err = read(dir, d.name+".pas")
	if err != nil {
		return d, err
	}
	if slices.Contains(s.factory, name) {
		d.support, err = read(dir, s.folder+"/factory.pas")
		if err != nil {
			return d, err
		}
		d.units += ", Factory"
	}
	if name == s.silent {
		return d, nil
	}
	d.expected = d.name + ".txt"
	d.want, err = read(dir, d.expected)
	if err != nil {
		return d, err
	}
	// TStringList.LoadFromFile followed by .Text terminates the last
	// line. Do not trim whitespace or discard any empty lines.
	d.want = strings.ReplaceAll(d.want, "\r\n", "\n")
	if d.want != "" && !strings.HasSuffix(d.want, "\n") {
		d.want += "\n"
	}
	return d, nil
}
