export function ancestors(parents: Readonly<Record<string, string | undefined>>, start: string): string[] { const seen = new Set<string>(); let current: string | undefined = start; while (current !== undefined && !seen.has(current)) { seen.add(current); current = parents[current]; } return [...seen]; }
export function run(): string[] { return ancestors({ a: "b", b: "a" }, "a"); }
