// RUN: m.f(1, true)
// RUN: m.g(1)
export function f(n: number, again: boolean): number { return again ? f(n, false) : n; }
export function g(v: string | number): string { return typeof v === "number" ? g("" + v) : v; }
