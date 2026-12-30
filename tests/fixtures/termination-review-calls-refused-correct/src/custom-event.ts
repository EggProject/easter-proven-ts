function step(): number { const given = { toString: (): string => "a" } as unknown as string; void new CustomEvent(given); return 1; }
export function run(): number { return step(); }
