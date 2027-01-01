export function f(all: Map<number, number>): number { let n = 0; while (all.size > 0) { const [key] = all.keys(); if (key === undefined) { break; } all.delete(key); n += 1; } return n; }
