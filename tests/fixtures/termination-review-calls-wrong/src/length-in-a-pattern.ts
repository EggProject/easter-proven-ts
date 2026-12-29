class V { valueOf(): number { const v: any = new V(); const a = [1]; [a.length] = [v]; return 1; } } export function f(): number { return Number(new V()); }
