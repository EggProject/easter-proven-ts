class Own extends Map<string, () => void> { public override set(key: string, run: () => void): this { run(); return super.set(key, run); } }
export function loop(): void { void new Own([["a", loop]]); }
