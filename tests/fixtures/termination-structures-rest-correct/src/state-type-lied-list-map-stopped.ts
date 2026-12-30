const lie = <T>(value: unknown): T => value as T;
export function h(v: string | number): number { return typeof v === "number" ? lie<string[]>([v]).map((one: string): number => h(one)).length : 1; }
