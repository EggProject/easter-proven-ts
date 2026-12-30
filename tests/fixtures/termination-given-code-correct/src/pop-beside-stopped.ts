export function f(values: number[], visit: (value: number) => void): void { while (values.length > 0) { const value = values.pop(); if (value !== undefined) { visit(value); } } }
