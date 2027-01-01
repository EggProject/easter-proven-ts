export function f(values: number[], visit: (value: number) => void): void { for (let index = 0; index < values.length; index += 0.5 ** 1100) { visit(index); } }
