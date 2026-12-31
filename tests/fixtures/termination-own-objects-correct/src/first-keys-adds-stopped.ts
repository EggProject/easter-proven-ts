export function f(all: Map<number, number>, done: (key: number) => void): void { while (all.size > 0) { const [key] = all.keys(); if (key === undefined) { break; } all.delete(key); done(key); } }
