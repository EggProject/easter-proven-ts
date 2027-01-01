const shared: Date = new Date(0);
shared.toISOString = (): string => show();
export function show(): string { return shared.toJSON(); }
