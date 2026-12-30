export function show(): void { (JSON.parse("{\"add\":1}", (key: string, value: unknown): unknown => key === "add" ? show : value) as Set<number>).add(1); }
