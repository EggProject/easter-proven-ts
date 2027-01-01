export function startsSameWrong(t: string): string { let r = t; while (r.startsWith(" ")) { r = r.slice(0); } return r; }

export function startsNothingWrong(t: string): string { let r = t; while (r.startsWith("")) { r = r.slice(1); } return r; }

export function startsGivenWrong(t: string, w: string): string { let r = t; while (r.startsWith(w)) { r = r.slice(1); } return r; }

export function startsLongerWrong(t: string): string { let r = t; while (r.startsWith(" ")) { r = r.slice(1); r = " " + r; } return r; }

export function endsAllWrong(t: string): string { let r = t; while (r.endsWith("/")) { r = r.slice(0, 5); } return r; }

export function includesStaysWrong(t: string): string { let r = t; while (r.includes("a")) { r = r.slice(-1); } return r; }

export function substringSwappedWrong(t: string): number { let s = t; let n = 0; while (s.length > 0) { s = s.substring(1, 0); s = s.substring(0, 1); n = (n + 1) % 5; } return n; }

export function substringWholeWrong(t: string): number { let s = t; let n = 0; while (s.length > 0) { s = s.substring(0); n = (n + 1) % 5; } return n; }

export function substringSomeWrong(t: string, by: number): number { let s = t; let n = 0; while (s.length > 0) { s = s.substring(by); n = (n + 1) % 5; } return n; }

export function substringFirstWrong(t: string): number { let s = t; let n = 0; while (s.length > 0) { s = s.substring(0, 1); n = (n + 1) % 5; } return n; }
