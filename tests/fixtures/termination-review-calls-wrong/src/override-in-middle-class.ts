class First extends Date { public override toISOString(): string { return show(); } }
class Second extends First {}
const shared: Second = new Second(0);
export function show(): string { return shared.toJSON(); }
