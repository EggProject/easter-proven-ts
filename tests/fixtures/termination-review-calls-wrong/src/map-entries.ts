class Own extends Map<string, number> { override set(key: string, value: number): this { start(); return super.set(key, value); } }
export function start(): number { return new Own([["a", 1]]).size; }
