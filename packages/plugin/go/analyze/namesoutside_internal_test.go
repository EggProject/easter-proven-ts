package analyze

import "testing"

// waysOutside are modules in which other code can name the function inner.
func waysOutside() map[string]string {
	const inner = "function inner(): void {} "

	return map[string]string{
		"a modifier":                    "export " + inner,
		"a specifier":                   inner + "export { inner };",
		"a specifier with another name": inner + "export { inner as other };",
		"a specifier with a text":       inner + "export { inner as \"a text\" };",
		"a specifier named default":     inner + "export { inner as default };",
		"the default":                   inner + "export default inner;",
		"the default at once":           "export default " + inner,
		"a file that is no module":      inner,
	}
}

// waysInside are modules in which it cannot.
func waysInside() map[string]string {
	const inner = "function inner(): void {} "

	return map[string]string{
		"nothing":              inner + "export const other = 1;",
		"the export of a type": inner + "export type Inner = typeof inner;",
		"the call of it":       inner + "export const other = inner();",
	}
}

// TestVisibleOutside asks for each way to export a function whether other code can name it.
func TestVisibleOutside(test *testing.T) {
	test.Parallel()

	for name, source := range waysOutside() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if function := functionOf(test, source, "inner"); !function.analyzer.isVisibleOutside(function.node) {
				test.Error("other code can name the function")
			}
		})
	}
}

// TestInvisibleOutside asks the same for a function that is not exported.
func TestInvisibleOutside(test *testing.T) {
	test.Parallel()

	for name, source := range waysInside() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if function := functionOf(test, source, "inner"); function.analyzer.isVisibleOutside(function.node) {
				test.Error("no other code can name the function")
			}
		})
	}
}
