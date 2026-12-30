const lie = <T>(value: unknown): T => value as T;
export function g(v: string | number): string { return typeof v === "number" ? g(lie<string>(v)) : v; }
