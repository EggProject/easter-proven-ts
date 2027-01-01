function* g(values: readonly number[], visit: (value: number) => void): Generator<number> { for (const value of values) { visit(value); yield value; } }
export function f(values: readonly number[], visit: (value: number) => void): number { let count = 0; for (const _value of g(values, visit)) { count += 1; } return count; }
