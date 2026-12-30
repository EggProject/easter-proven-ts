export function show(): number { const all: Set<() => number> = new Set([show]); return all.size; }
