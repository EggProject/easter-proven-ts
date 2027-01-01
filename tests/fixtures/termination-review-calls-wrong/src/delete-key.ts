class V { toString(): string { const o: any = {}; const v: any = new V(); delete o[v]; return ""; } } export function f(): string { return String(new V()); }
