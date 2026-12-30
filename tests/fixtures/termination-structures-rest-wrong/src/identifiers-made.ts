export function reach(start: number): number { const seen = new Set<number>(); const open: number[] = [start]; while (open.length > 0) { const id = open.pop(); if (id === undefined || seen.has(id)) { continue; } seen.add(id); open.push(id + 1); } return seen.size; }
export function run(): number { return reach(0); }
