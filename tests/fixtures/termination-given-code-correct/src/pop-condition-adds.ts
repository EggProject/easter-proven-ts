export function f(values: number[], visit: (value: number) => void): void { let value = values.pop(); while (value !== undefined) { visit(value); value = values.pop(); } }
