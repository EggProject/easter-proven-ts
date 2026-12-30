interface File1 { readonly kind: "file"; readonly size: number }
interface Folder1 { readonly kind: "folder"; entries: Node1[] }
type Node1 = File1 | Folder1;
export function walk(node: Node1): number[] { return [(node.kind === "file" ? node.size : 0), ...(node.kind === "folder" ? node.entries : []).flatMap((child: Node1): number[] => walk(child))]; }
export function run(): string { const root: Node1 = { kind: "folder", entries: [{ kind: "file", size: 2 }, { kind: "folder", entries: [{ kind: "file", size: 5 }] }] }; return String(walk(root)); }
