export function each(values: readonly number[], visit: (value: number) => void, depth: number): void { for (const value of values) { visit(value); if (depth > 0) { each(values, visit, depth); } } }
