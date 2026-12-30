const state = { done: false };
function* steps(): Generator<number> { while (!state.done) { state.done = true; yield 1; } }
export function f(): number { let sum = 0; for (const value of steps()) { sum += value; state.done = false; } return sum; }
