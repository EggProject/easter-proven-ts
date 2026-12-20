// Package config reads the plugin entry of tsconfig compilerOptions.plugins.
// README.md documents every key in Keys; a unit test enforces it.
package config

import (
	"encoding/json"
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
	Exclude []string
	Z3Path  string
	Rlimit  uint64
}

type entry struct {
	Name   string                     `json:"name"`
	Config map[string]json.RawMessage `json:"config"`
}

// Parse extracts this plugin's options from the --plugins-json payload.
func Parse(pluginsJSON string) (Options, error) {
	opts := Options{Rlimit: DefaultRlimit}
	if strings.TrimSpace(pluginsJSON) == "" {
		return opts, nil
	}
	var entries []entry
	if err := json.Unmarshal([]byte(pluginsJSON), &entries); err != nil {
		return opts, fmt.Errorf("--plugins-json is not valid JSON: %v", err)
	}
	known := map[string]bool{"transform": true, "enabled": true}
	for _, k := range Keys {
		known[k.Name] = true
	}
	for _, e := range entries {
		if e.Name != PluginName {
			continue
		}
		var unknown []string
		for k := range e.Config {
			if !known[k] {
				unknown = append(unknown, k)
			}
		}
		sort.Strings(unknown)
		if len(unknown) > 0 {
			return opts, fmt.Errorf("unknown option(s) %s in the %s plugin entry; known options: exclude, z3Path, rlimit", strings.Join(unknown, ", "), PluginName)
		}
		if raw, ok := e.Config["exclude"]; ok {
			if err := json.Unmarshal(raw, &opts.Exclude); err != nil {
				return opts, fmt.Errorf(`option "exclude" must be an array of package names`)
			}
			for _, x := range opts.Exclude {
				if strings.TrimSpace(x) == "" {
					return opts, fmt.Errorf(`option "exclude" must not contain empty names`)
				}
			}
		}
		if raw, ok := e.Config["z3Path"]; ok {
			if err := json.Unmarshal(raw, &opts.Z3Path); err != nil || opts.Z3Path == "" {
				return opts, fmt.Errorf(`option "z3Path" must be a non-empty string`)
			}
		}
		if raw, ok := e.Config["rlimit"]; ok {
			var f float64
			if err := json.Unmarshal(raw, &f); err != nil || f < 1 || f != math.Trunc(f) || f > 1e15 {
				return opts, fmt.Errorf(`option "rlimit" must be a positive integer`)
			}
			opts.Rlimit = uint64(f)
		}
	}
	return opts, nil
}

// Excluded reports whether a package name is in the exclude list. A scoped
// entry such as "@scope" matches every package of that scope.
func (o Options) Excluded(pkg string) bool {
	for _, x := range o.Exclude {
		if pkg == x || (strings.HasPrefix(x, "@") && !strings.Contains(x, "/") && strings.HasPrefix(pkg, x+"/")) {
			return true
		}
	}
	return false
}
