export function f(n: number, again: boolean): number { return again ? f(n, false) : n; }
