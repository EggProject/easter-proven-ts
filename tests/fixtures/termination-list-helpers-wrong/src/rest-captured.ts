export function f(all: number[]): number { let n = 0; const [, ...rest] = all; const same = rest; for (const value of same) { rest.push(value); n++; } return n; }
