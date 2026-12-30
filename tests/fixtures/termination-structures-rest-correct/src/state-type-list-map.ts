export function h(v: string | number): number { return typeof v === "number" ? [String(v)].map((one: string): number => h(one)).length : 1; }
