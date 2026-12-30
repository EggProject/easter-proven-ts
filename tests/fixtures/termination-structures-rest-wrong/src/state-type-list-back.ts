export function g(v: string | readonly string[]): number { if (typeof v === "string") { return g([v]); } return g(v.join(",")); }
