export function f(n: number, again: boolean): number { return again ? g(n, false) : n; }
export function g(n: number, again: boolean): number { return f(n + 1, again); }
