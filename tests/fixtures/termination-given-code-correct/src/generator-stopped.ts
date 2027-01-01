export function* g(values: readonly number[], visit: (value: number) => void): Generator<number> { for (const value of values) { visit(value); yield value; } }
