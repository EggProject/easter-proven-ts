export function f(values: ReadonlyMap<number, number>, visit: (value: number) => void): void { for (const [key] of values.entries()) { visit(key); } }
