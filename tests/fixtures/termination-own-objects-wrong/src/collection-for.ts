export function f(value: number): number { const all = new Set<(value: number) => number>([f]); let sum = 0; for (const one of all) { sum += one(value); } return sum; }
