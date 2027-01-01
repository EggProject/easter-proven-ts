export function f(values: readonly number[], visit?: (value: number) => void): void { for (const value of values) { visit?.(value); } }
