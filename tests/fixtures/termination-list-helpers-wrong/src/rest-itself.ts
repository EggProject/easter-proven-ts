export function f(all: number[]): number { let n = 0; const [, ...rest] = all; for (const value of rest) { rest.push(value); n++; } return n; }
