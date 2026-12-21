// Package configuration reads the plugin entry of tsconfig compilerOptions.plugins.
// README.md documents every key Keys returns; a unit test enforces it.
package configuration

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// PluginName is the name the descriptor reports to ttsc.
const PluginName = "@easter-proven-ts/plugin"

// emptyLength is the length of an empty list.
const emptyLength = 0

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
	}
}

// Options is the parsed configuration.
type Options struct {
	Exclude []string
}

// Defaults returns the options of a plugin entry without configuration.
func Defaults() Options {
	return Options{Exclude: nil}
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
	names := make([]string, emptyLength, len(Keys()))

	for _, key := range Keys() {
		known[key.Name] = true
		names = append(names, key.Name)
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
		"unknown option(s) %s in the %s plugin entry; known options: %s",
		strings.Join(unknown, ", "),
		PluginName,
		strings.Join(names, ", "),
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
