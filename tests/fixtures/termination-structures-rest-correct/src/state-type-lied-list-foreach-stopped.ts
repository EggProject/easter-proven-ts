const lie = <T>(value: unknown): T => value as T;
export function h(v: string | number): void { if (typeof v === "number") { lie<string[]>([v]).forEach((one: string): void => { h(one); }); } }
