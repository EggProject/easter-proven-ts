export function f(n: number, again: boolean): number { if (!again) { return n; } const inner = (again: boolean): number => f(n, again); return inner(true); }
