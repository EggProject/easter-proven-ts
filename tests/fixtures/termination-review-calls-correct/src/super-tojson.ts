class Own extends Date { override toJSON(): string { return super.toJSON(); } }
export function show(): string { return JSON.stringify(new Own(0)); }
