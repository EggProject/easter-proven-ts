export function f(rows: readonly (readonly number[])[], visit: (value: number) => void): void { for (const row of rows) { for (const cell of row) { visit(cell); } } }
