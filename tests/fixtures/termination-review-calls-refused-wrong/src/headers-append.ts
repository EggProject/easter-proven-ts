function step(): number { const given = { toString: (): string => String(step()) } as unknown as string; new Headers().append(given, "a"); return 1; }
export function run(): number { return step(); }
