export function f(value: number): number { const [one] = new Set<(value: number) => number>([f]); return one === undefined ? 0 : one(value); }
