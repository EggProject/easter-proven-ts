export function f(values: number[], visit: (value: number) => void): void { let index = 0; do { visit(index); index += 1; } while (index < values.length); }
