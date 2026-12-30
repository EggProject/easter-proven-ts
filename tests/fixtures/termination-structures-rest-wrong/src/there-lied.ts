const lie = <T>(value: unknown): T => value as T;
export function reach(start: string, graph: ReadonlyMap<string, readonly string[]>): number { const from = new Map<string, string>(); const open: string[] = [start]; let sum = 0; while (open.length > 0) { const name = open.pop(); if (name === undefined || from.get(name) !== undefined) { continue; }  from.set(name, lie<string>(undefined)); sum += 1; open.push(...(graph.get(name) ?? [])); } return sum; }
export function run(): number { return reach("a", new Map([["a", ["b"]], ["b", ["a"]]])); }
