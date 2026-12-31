export function f(items: number[], given: Iterable<number>): number { let n = 0; for (const item of items) { const [one] = given; n += item + (one ?? 0); } return n; }
