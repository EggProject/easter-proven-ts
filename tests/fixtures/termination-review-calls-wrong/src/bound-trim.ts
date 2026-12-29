class V { toString(): string { return "".trim.bind(new V() as any)(); } } export function f(): string { return String(new V()); }
