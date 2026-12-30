interface File1 { readonly kind: "file"; readonly size: number }
interface Folder1 { readonly kind: "folder"; entriesOf30: Node1[] }
type Node1 = File1 | Folder1;
export function walk(node: Node1): number { const open: Node1[] = [node]; let sum = 0; while (open.length > 0) { const nextOf30 = open.shift(); if (nextOf30 === undefined) { continue; } sum += (nextOf30.kind === "file" ? nextOf30.size : 0); open.push(...(nextOf30.kind === "folder" ? nextOf30.entriesOf30 : [])); } return sum; }
export function run(): string { const root: Node1 = { kind: "folder", entriesOf30: [{ kind: "file", size: 2 }, { kind: "folder", entriesOf30: [{ kind: "file", size: 5 }] }] }; if (root.kind === "folder") { root.entriesOf30.push(root); } return String(walk(root)); }
