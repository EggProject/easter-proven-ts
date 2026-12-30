export function f(n: number, done: boolean): number { if (done) { return n; } return f(n * 2, true); }
