export function f(all: Set<number>): number { let n = 0; while (all.size > 0) { const [key] = all.values(); if (key === undefined) { break; } all.delete(key); n += 1; } return n; }
