export function g(v: string | readonly string[]): number { if (!Array.isArray(v)) { return g([String(v)]); } return v.length; }
