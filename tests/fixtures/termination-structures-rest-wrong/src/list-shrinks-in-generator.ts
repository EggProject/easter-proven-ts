function* all(list: number[]): Generator<number> { while (list.length > 0) { const last = list.pop(); if (last !== undefined) { yield last; } } }
export function f(): number { const list = [1, 2]; let sum = 0; for (const value of all(list)) { sum += value; list.push(value); } return sum; }
