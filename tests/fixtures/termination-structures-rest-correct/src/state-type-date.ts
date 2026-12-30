export function g(v: string | Date): number { return typeof v === "string" ? g(new Date(v)) : v.getTime(); }
