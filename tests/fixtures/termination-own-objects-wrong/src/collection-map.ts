export function f(value: number): number { const all = new Map<string, (value: number) => number>([["f", f]]); const one = all.get("f"); return one === undefined ? 0 : one(value); }
