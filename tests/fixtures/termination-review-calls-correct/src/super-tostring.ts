class Own extends Error { override toString(): string { return super.toString(); } }
export function show(): string { return String(new Own("a")); }
