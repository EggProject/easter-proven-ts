package analyze

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// "exports" and "imports" of a package.json give a file for each condition, and a runner
// takes the first condition that it sets, in the order in which they are written
// (https://nodejs.org/api/packages.html, Conditional exports). A map of Go has no order, so
// this file reads the two fields with theirs.

// orderedEntries is an object of JSON with the order of its keys.
type orderedEntries struct {
	values map[string]any
	keys   []string
}

// UnmarshalJSON reads an object with the order of its keys.
func (entries *orderedEntries) UnmarshalJSON(text []byte) error {
	entries.values, entries.keys = map[string]any{}, nil

	decoder := json.NewDecoder(bytes.NewReader(text))

	_, openError := decoder.Token()
	if openError != nil {
		return fmt.Errorf("the object cannot be read: %w", openError)
	}

	for decoder.More() {
		entryError := entries.readEntry(decoder)
		if entryError != nil {
			return entryError
		}
	}

	return nil
}

func (entries *orderedEntries) readEntry(decoder *json.Decoder) error {
	key, keyError := decoder.Token()
	if keyError != nil {
		return fmt.Errorf("a key cannot be read: %w", keyError)
	}

	var written json.RawMessage

	valueError := decoder.Decode(&written)
	if valueError != nil {
		return fmt.Errorf("the value of a key cannot be read: %w", valueError)
	}

	name := fmt.Sprint(key)
	if !slices.Contains(entries.keys, name) {
		entries.keys = append(entries.keys, name)
	}

	entries.values[name] = orderedValue(written)

	return nil
}

// orderedValue is a value of JSON whose objects are orderedEntries, or nil when it cannot
// be read.
func orderedValue(written json.RawMessage) any {
	switch text := bytes.TrimSpace(written); {
	case bytes.HasPrefix(text, []byte("{")):
		entries := &orderedEntries{values: nil, keys: nil}
		if json.Unmarshal(text, entries) == nil {
			return entries
		}
	case bytes.HasPrefix(text, []byte("[")):
		return orderedParts(text)
	default:
		var value any
		if json.Unmarshal(text, &value) == nil {
			return value
		}
	}

	return nil
}

func orderedParts(text []byte) any {
	var parts []json.RawMessage
	if json.Unmarshal(text, &parts) != nil {
		return nil
	}

	values := make([]any, settings.EmptyLength, len(parts))
	for _, part := range parts {
		values = append(values, orderedValue(part))
	}

	return values
}

// entryReader collects the targets that a runner can take for one entry of "exports" or
// "imports", whatever conditions it sets.
type entryReader struct {
	// isFollowed says which conditions count.
	isFollowed func(condition string) bool
	// isThere reports whether a target is a file of the package that every runner takes.
	isThere func(target string) bool
	// starred is the text for each * in a target, or "*".
	starred string
	targets []string
}

// targetsOf returns the files and packages that "exports" or "imports" of the package.json
// in a folder gives for a name, under every condition that isFollowed accepts, because the
// options of whoever runs the program choose the conditions.
func (manifests *packageManifests) targetsOf(
	folder string, entries any, name string, isFollowed func(condition string) bool,
) []string {
	mapped, isMap := entries.(*orderedEntries)
	if !isMap || !slices.ContainsFunc(mapped.keys, isEntryName) {
		mapped = &orderedEntries{keys: []string{wholePackage}, values: map[string]any{wholePackage: entries}}
	}

	match := matchEntry(mapped.keys, name)
	reader := &entryReader{
		isFollowed: isFollowed, starred: anyText, targets: nil,
		isThere: func(target string) bool {
			return isTakenByEveryRunner(target) && fileExists(manifests.program, path.Join(folder, target))
		},
	}

	// Without a * in the key, one in a target is a part of the name.
	if strings.Contains(match.key, anyText) {
		reader.starred = match.text
	}

	reader.read(mapped.values[match.key])
	slices.Sort(reader.targets)

	return slices.Compact(reader.targets)
}

// read adds the targets in the value of an entry, and reports whether every runner takes
// one of them, so that nothing behind the value counts. The value null, which refuses the
// name, has none.
func (reader *entryReader) read(value any) bool {
	switch entry := value.(type) {
	case nil:
		return true
	case string:
		target := strings.ReplaceAll(entry, anyText, reader.starred)
		reader.targets = append(reader.targets, target)

		return true
	case []any:
		return reader.readParts(entry)
	case *orderedEntries:
		return reader.readConditions(entry)
	default:
		return false
	}
}

// readParts adds the targets of a list, whose first part that a runner can take counts.
// Node.js passes over one with another form, and webpack over one without a file.
func (reader *entryReader) readParts(parts []any) bool {
	return slices.ContainsFunc(parts, func(part any) bool {
		before := len(reader.targets)

		return reader.read(part) && !slices.ContainsFunc(reader.targets[before:], func(target string) bool {
			return !reader.isThere(target)
		}) && len(reader.targets) > before
	})
}

// isTakenByEveryRunner reports whether no runner refuses the form of a target and passes over
// it. Node.js refuses one without ./ at its start, and one with a segment . or .. or
// node_modules behind that, also when it is written in another way
// (https://nodejs.org/api/esm.html, PACKAGE_TARGET_RESOLVE).
func isTakenByEveryRunner(target string) bool {
	inPackage, isRelativeToPackage := strings.CutPrefix(target, currentFolder+separator)

	return isRelativeToPackage && isPlainPath(inPackage) && path.Clean(inPackage) == inPackage &&
		!slices.ContainsFunc(strings.Split(inPackage, separator), func(segment string) bool {
			return segment == folderAbove || strings.EqualFold(segment, settings.NodeModules)
		})
}

// readConditions adds the targets of the conditions in their order. Every runner sets the
// condition default, and either import or require.
func (reader *entryReader) readConditions(entries *orderedEntries) bool {
	certain := map[string]bool{}

	for _, condition := range entries.keys {
		if !reader.isFollowed(condition) {
			continue
		}

		certain[condition] = reader.read(entries.values[condition])
		if certain[defaultExport] || certain["import"] && certain[requireName] {
			return true
		}
	}

	return false
}
