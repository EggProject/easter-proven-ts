package analyze

import (
	"strings"
	"testing"
)

// Every function of the list names the clause that shows that it ends, and the
// functions that run the listeners of an event are not in it.
func TestEndingFunctionsNameTheirClauses(test *testing.T) {
	test.Parallel()

	functions := endingFunctions()
	for name, function := range functions {
		if !strings.HasPrefix(function.clause, "sec-") && !strings.HasPrefix(function.clause, "https://") {
			test.Errorf("%s has the clause %q", name, function.clause)
		}
	}

	for _, name := range []string{
		"EventTarget.dispatchEvent", "AbortController.abort", "EventEmitter.emit", "HTMLElement.click", "Reflect.apply",
	} {
		if _, listed := functions[name]; listed {
			test.Errorf("%s runs code of the project that no edge shows", name)
		}
	}
}
