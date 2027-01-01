export function f(values: number[], visit: (value: number) => void): void { for (let index = 0; index < values.length * 1000; index += 1) { visit(index); } }
