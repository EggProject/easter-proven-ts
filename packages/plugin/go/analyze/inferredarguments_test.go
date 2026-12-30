package analyze_test

import "testing"

// useReducer gives a function whose parameter has the type that TypeScript works
// out from another function.
const useReducer = `
declare function useReducer<State, Action>(
  reduce: (state: State, action: Action) => State, initial: State,
): [State, (action: Action) => void];
`

func TestCorrectArgumentsOfFunctionsWithAnInferredType(test *testing.T) {
	test.Parallel()

	expectCorrectPrograms(test, map[string]string{
		"a text that is one of the possible ones": useReducer + `
const step = (state: number, action: "up" | "down"): number => (action === "up" ? state + 1 : state - 1);
export function correct(): void { const [, send] = useReducer(step, 0); send("up"); }
`,
		"true, null and undefined": useReducer + `
const step = (state: number, action: boolean | null | undefined): number => (action === true ? state + 1 : state);
export function correct(): void { const [, send] = useReducer(step, 0); send(true); send(null); send(undefined); }
`,
		"a condition behind type arguments that are written": useReducer + `
const step = (state: number, action: PositiveNumber): number => state + action;
export function correct(): void { const [, send] = useReducer<number, PositiveNumber>(step, 0); send(1); }
`,
	})
}

// TypeScript shows number for a type with a condition, so the condition can be
// lost where the type arguments are not written.
func TestWrongArgumentsOfFunctionsWithAnInferredType(test *testing.T) {
	test.Parallel()

	expectWrongPrograms(test, map[string]reportedProgram{
		"a number": {want: isUnfollowed(), source: useReducer + `
const step = (state: number, action: PositiveNumber): number => state + action;
export function wrong(): void { const [, send] = useReducer(step, 0); send(-1); }
`},
		"a number or a text": {want: isUnfollowed(), source: useReducer + `
const step = (state: number, action: PositiveNumber | "none"): number => (action === "none" ? state : state + action);
export function wrong(): void { const [, send] = useReducer(step, 0); send(-1); }
`},
		"a field of an object": {want: isUnfollowed(), source: useReducer + `
const step = (state: number, action: { by: PositiveNumber }): number => state + action.by;
export function wrong(): void { const [, send] = useReducer(step, 0); send({ by: -1 }); }
`},
		"a condition behind type arguments that are written": {want: isViolated(), source: useReducer + `
const step = (state: number, action: PositiveNumber): number => state + action;
export function wrong(): void { const [, send] = useReducer<number, PositiveNumber>(step, 0); send(-1); }
`},
	})
}
