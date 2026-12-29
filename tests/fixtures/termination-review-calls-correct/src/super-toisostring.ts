class Own extends Date { override toISOString(): string { return super.toISOString(); } }
export function show(): string { return new Own(0).toJSON(); }
