export function f(n: number, again: boolean): number { return again ? f(n + 1, !again) : f(n, true); }
