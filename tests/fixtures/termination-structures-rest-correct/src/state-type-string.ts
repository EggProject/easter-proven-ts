export function g(v: string | number): string { if (typeof v !== "string") { return g(String(v)); } return v; }
