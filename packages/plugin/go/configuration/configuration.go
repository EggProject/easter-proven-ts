// Package config reads the plugin entry of tsconfig compilerOptions.plugins.
// README.md documents every key in Keys; a unit test enforces it.
package configuration

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// PluginName is the name the descriptor reports to ttsc.
const PluginName = "@ts-contracts/plugin"

// DefaultRlimit is z3's deterministic resource limit per proof obligation.
const DefaultRlimit = 50_000_000

// Key documents one option.
type Key struct {
	Name        string
	Description string
}

// Keys lists every option the plugin reads ("transform" and "enabled" belong to ttsc).
var Keys = []Key{
	{"exclude", "package names whose functions are not analysed; their call results are treated as unknown values"},
	{"z3Path", "path to the z3 binary, relative to the tsconfig directory; overrides TS_CONTRACTS_Z3 and PATH"},
	{"rlimit", "z3 resource limit per proof obligation (deterministic, unlike a timeout)"},
}

// Options is the parsed configuration.
type Options struct {
	Z3Path  string
	Exclude []string
	Rlimit  uint64
}

type entry struct {
	Config map[string]json.RawMessage `json:"config"`
	Name   string                     `json:"name"`
}

// Parse extracts this plugin's options from the --plugins-json payload.
func Parse(pluginsJSON string) (Options, error) {
	options := Options{Rlimit: DefaultRlimit}
	if strings.TrimSpace(pluginsJSON) == "" {
		return options, nil
	}

	var entries []entry

	parseError := json.Unmarshal([]byte(pluginsJSON), &entries)
	if parseError != nil {
		return options, fmt.Errorf("--plugins-json is not valid JSON: %w", parseError)
	}

	known := map[string]bool{"transform": true, "enabled": true}
	for _, key := range Keys {
		known[key.Name] = true
	}

	for _, item := range entries {
		if item.Name != PluginName {
			continue
		}

		var unknown []string

		for key := range item.Config {
			if !known[key] {
				unknown = append(unknown, key)
			}
		}

		sort.Strings(unknown)

		if len(unknown) > 0 {
			return options, fmt.Errorf(
				"unknown option(s) %s in the %s plugin entry; known options: exclude, z3Path, rlimit",
				strings.Join(unknown, ", "),
				PluginName,
			)
		}

		if raw, found := item.Config["exclude"]; found {
			parseError := json.Unmarshal(raw, &options.Exclude)
			if parseError != nil {
				return options, errors.New(`option "exclude" must be an array of package names`)
			}

			for _, value := range options.Exclude {
				if strings.TrimSpace(value) == "" {
					return options, errors.New(`option "exclude" must not contain empty names`)
				}
			}
		}

		if raw, found := item.Config["z3Path"]; found {
			parseError := json.Unmarshal(raw, &options.Z3Path)
			if parseError != nil || options.Z3Path == "" {
				return options, errors.New(`option "z3Path" must be a non-empty string`)
			}
		}

		if raw, found := item.Config["rlimit"]; found {
			var number float64

			parseError := json.Unmarshal(raw, &number)
			if parseError != nil || number < 1 || number != math.Trunc(number) || number > 1e15 {
				return options, errors.New(`option "rlimit" must be a positive integer`)
			}

			options.Rlimit = uint64(number)
		}
	}

	return options, nil
}

// Excluded reports whether a package name is in the exclude list. A scoped
// entry such as "@scope" matches every package of that scope.
func (observed Options) Excluded(packageName string) bool {
	for _, value := range observed.Exclude {
		if packageName == value ||
			(strings.HasPrefix(value, "@") && !strings.Contains(value, "/") && strings.HasPrefix(packageName, value+"/")) {
			return true
		}
	}

	return false
}
