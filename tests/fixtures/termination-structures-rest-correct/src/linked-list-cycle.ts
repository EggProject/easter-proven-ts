interface Link { readonly value: number; next: Link | null }
export function hasCycle(head: Link | null): boolean { const seen = new Set<Link>(); let current = head; while (current !== null) { if (seen.has(current)) { return true; } seen.add(current); current = current.next; } return false; }
export function run(): boolean { const a: Link = { value: 1, next: null }; a.next = a; return hasCycle(a); }
