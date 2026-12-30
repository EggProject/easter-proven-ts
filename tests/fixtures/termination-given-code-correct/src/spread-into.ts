export function f(values: readonly number[], make: (value: number) => number): number[] { const all: number[] = []; for (const value of values) { all.push(make(value)); } return all; }
