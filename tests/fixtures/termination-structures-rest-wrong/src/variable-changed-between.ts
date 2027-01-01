interface Link { readonly value: number; readonly first: Link | undefined; next: Link }
export function count(start: Link): number { const seen = new Set<Link>(); let current: Link = start; while (!seen.has(current)) { current = current.next; seen.add(start); } return seen.size; }
export function run(): number { const b: any = { value: 2, first: undefined }; b.next = b; const a: any = { value: 1, first: undefined, next: b }; return count(a); }
