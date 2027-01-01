function* steps(): Generator<number> { let isDone = false; while (!isDone) { isDone = true; yield 1; } }
export function f(): number { let sum = 0; for (const value of steps()) { sum += value; } return sum; }
