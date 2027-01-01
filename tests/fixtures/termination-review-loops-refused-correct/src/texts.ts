export function startsCorrect(t: string): string { let r = t; while (r.startsWith(" ")) { r = r.slice(1); } return r; }

export function endsCorrect(t: string): string { let r = t; while (r.endsWith("/")) { r = r.slice(0, -1); } return r; }

export function substringCorrect(t: string): number { let s = t; let n = 0; while (s.length > 0) { s = s.substring(1); n = (n + 1) % 5; } return n; }

export function substringNothingCorrect(t: string): number { let s = t; let n = 0; while (s.length > 0) { s = s.substring(0, 0); n = (n + 1) % 5; } return n; }

export function substringFirstCorrect(t: string): number { let s = t; let n = 0; while (s.length > 1) { s = s.substring(0, 1); n = (n + 1) % 5; } return n; }
