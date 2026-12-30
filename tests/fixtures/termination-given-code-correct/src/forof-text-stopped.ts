export function f(values: readonly string[], visit: (value: string) => void): void { for (const value of values) { visit(value); } }
