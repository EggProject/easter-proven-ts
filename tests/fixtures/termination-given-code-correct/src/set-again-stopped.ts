export function f(values: ReadonlySet<number>, visit: (value: number) => void): void { for (const value of values) { visit(value); } }
