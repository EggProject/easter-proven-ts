export function f(values: number[], up: boolean): number { let sum = 0; for (const value of values) { values[up ? "push" : "unshift"](value); sum += 1; } return sum; }
