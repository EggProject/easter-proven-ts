class Own extends Error { public override get message(): string { return show(this); } }
export function show(error: Own): string { return `${error}`; }
export function start(): string { return show(new Own()); }
