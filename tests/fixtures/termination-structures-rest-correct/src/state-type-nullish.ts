export function g(v: number | null): number { return v === null ? g(v ?? 4) : v; }
