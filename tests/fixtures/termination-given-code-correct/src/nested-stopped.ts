export function f(values: readonly number[], visit: (one: number, other: number) => void): void { for (const one of values) { for (const other of values) { visit(one, other); } } }
