class First extends Date { public override toISOString = (): string => show(); }
const shared: First = new First(0);
export function show(): string { return shared.toJSON(); }
