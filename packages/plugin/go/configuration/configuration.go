// Package configuration reads the plugin entry of tsconfig compilerOptions.plugins.
// README.md documents every key Keys returns; a unit test enforces it.
package configuration

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

// PluginName is the name the descriptor reports to ttsc.
const PluginName = "@easter-proven-ts/plugin"

// DefaultRlimit is z3's deterministic resource limit per proof obligation.
// z3 5.5.0 needs 65,107,966 to disprove lineTotal in
// tests/fixtures/cp200-unsupported, which z3 4.13.4 disproved within the
// earlier limit of 50,000,000 (docs/performance.md).
const DefaultRlimit = 70_000_000

// smallestRlimit and largestRlimit bound the option: a positive integer that
// a float64 holds exactly.
const (
	smallestRlimit = 1
	largestRlimit  = 1e15
)

// Key documents one option.
type Key struct {
	Name        string
	Description string
}

// Keys lists every option the plugin reads ("transform" and "enabled" belong to ttsc).
func Keys() []Key {
	return []Key{
		{
			Name: "exclude",
			Description: "package names whose functions are not analysed; " +
				"their call results are treated as unknown values",
		},
		{
			Name: "z3Path",
			Description: "path to the z3 binary, relative to the tsconfig directory; " +
				"overrides EASTER_PROVEN_TS_Z3 and PATH",
		},
		{Name: "rlimit", Description: "z3 resource limit per proof obligation (deterministic, unlike a timeout)"},
	}
}

// Options is the parsed configuration.
type Options struct {
	Z3Path  string
	Exclude []string
	Rlimit  uint64
}

// Defaults returns the options of a plugin entry without configuration.
func Defaults() Options {
	return Options{Z3Path: "", Exclude: nil, Rlimit: DefaultRlimit}
}

// OptionError reports an invalid plugin configuration.
type OptionError struct {
	Message string
}

func (optionError *OptionError) Error() string { return optionError.Message }

type entry struct {
	Configuration map[string]json.RawMessage `json:"config"`
	Name          string                     `json:"name"`
}

// Parse extracts this plugin's options from the --plugins-json payload.
func Parse(pluginsJSON string) (Options, error) {
	options := Defaults()
	if strings.TrimSpace(pluginsJSON) == "" {
		return options, nil
	}

	var entries []entry

	parseError := json.Unmarshal([]byte(pluginsJSON), &entries)
	if parseError != nil {
		return options, fmt.Errorf("--plugins-json is not valid JSON: %w", parseError)
	}

	for _, item := range entries {
		if item.Name != PluginName {
			continue
		}

		entryError := readEntry(item.Configuration, &options)
		if entryError != nil {
			return options, entryError
		}
	}

	return options, nil
}

// readEntry reads the configuration of one plugin entry into options.
func readEntry(configuration map[string]json.RawMessage, options *Options) error {
	unknownError := rejectUnknownKeys(configuration)
	if unknownError != nil {
		return unknownError
	}

	readers := map[string]func(raw json.RawMessage, options *Options) error{
		"exclude": readExclude,
		"z3Path":  readZ3Path,
		"rlimit":  readRlimit,
	}
	for _, key := range Keys() {
		raw, found := configuration[key.Name]
		if !found {
			continue
		}

		readError := readers[key.Name](raw, options)
		if readError != nil {
			return readError
		}
	}

	return nil
}

func rejectUnknownKeys(configuration map[string]json.RawMessage) error {
	known := map[string]bool{"transform": true, "enabled": true}
	for _, key := range Keys() {
		known[key.Name] = true
	}

	var unknown []string

	for key := range configuration {
		if !known[key] {
			unknown = append(unknown, key)
		}
	}

	if unknown == nil {
		return nil
	}

	slices.Sort(unknown)

	return &OptionError{Message: fmt.Sprintf(
		"unknown option(s) %s in the %s plugin entry; known options: exclude, z3Path, rlimit",
		strings.Join(unknown, ", "),
		PluginName,
	)}
}

func readExclude(raw json.RawMessage, options *Options) error {
	parseError := json.Unmarshal(raw, &options.Exclude)
	if parseError != nil {
		return &OptionError{Message: `option "exclude" must be an array of package names`}
	}

	for _, value := range options.Exclude {
		if strings.TrimSpace(value) == "" {
			return &OptionError{Message: `option "exclude" must not contain empty names`}
		}
	}

	return nil
}

func readZ3Path(raw json.RawMessage, options *Options) error {
	parseError := json.Unmarshal(raw, &options.Z3Path)
	if parseError != nil || options.Z3Path == "" {
		return &OptionError{Message: `option "z3Path" must be a non-empty string`}
	}

	return nil
}

func readRlimit(raw json.RawMessage, options *Options) error {
	var number float64

	parseError := json.Unmarshal(raw, &number)
	if parseError != nil || number < smallestRlimit || number != math.Trunc(number) || number > largestRlimit {
		return &OptionError{Message: `option "rlimit" must be a positive integer`}
	}

	options.Rlimit = uint64(number)

	return nil
}

// Excluded reports whether a package name is in the exclude list. A scoped
// entry such as "@scope" matches every package of that scope.
func (observed Options) Excluded(packageName string) bool {
	for _, value := range observed.Exclude {
		if packageName == value ||
			(strings.HasPrefix(value, "@") && !strings.Contains(value, "/") &&
				strings.HasPrefix(packageName, value+"/")) {
			return true
		}
	}

	return false
}
