interface File1 { readonly kind: "file"; readonly size: number }
interface Folder1 { readonly kind: "folder"; entries: Node1[] }
type Node1 = File1 | Folder1;
export function walk(node: Node1): number { const open: Node1[] = [node]; let sum = 0; let next: Node1 | undefined; while ((next = open.shift()) !== undefined) { sum += (next.kind === "file" ? next.size : 0); open.unshift(...(next.kind === "folder" ? next.entries : [])); } return sum; }
export function run(): string { const root: Node1 = { kind: "folder", entries: [{ kind: "file", size: 2 }, { kind: "folder", entries: [{ kind: "file", size: 5 }] }] }; return String(walk(root)); }
