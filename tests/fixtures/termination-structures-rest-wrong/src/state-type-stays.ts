export function g(v: string | number): string { return typeof v === "number" ? g(v + 1) : v; }
