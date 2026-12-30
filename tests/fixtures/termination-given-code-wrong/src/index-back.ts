export function f(values: number[], visit: (value: number) => void): void { for (let index = 0; index < values.length; index++) { visit(index); if (index > 5) { index = 0; } index -= 1; } }
