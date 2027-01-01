class Own extends Map<string, number> { override set(key: string, value: number): this { super.set(key, value + 1); return this; } }
export function start(): number { return new Own([["a", 1]]).size; }
