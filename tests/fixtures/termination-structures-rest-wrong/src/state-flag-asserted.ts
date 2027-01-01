export function f(n: number, again: boolean): number { return again ? f(n, true as unknown as false) : n; }
