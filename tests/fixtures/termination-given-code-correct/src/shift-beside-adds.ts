export function f(values: number[], visit: (value: number) => void): void { while (values.length > 0) { const value = values.shift(); if (value !== undefined) { visit(value); } } }
