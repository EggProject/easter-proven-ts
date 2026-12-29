const kept: number[] = [];
Object.assign(kept, { join: (): string => show() });
export function show(): string { return String(kept); }
