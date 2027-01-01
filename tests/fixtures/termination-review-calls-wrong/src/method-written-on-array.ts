const shared: number[] = [];
shared.join = (): string => show();
export function show(): string { return shared.toString(); }
