let remaining = 3;
export function f(value: number): number { if (remaining < 1) { return 0; } remaining = remaining - 1; return f(value); }
