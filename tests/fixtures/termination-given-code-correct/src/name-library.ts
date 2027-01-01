export function f(rows: readonly (readonly string[])[]): number { let n = 0; for (const row of rows) { n += row.map(Number).filter(Boolean).length; } return n; }
