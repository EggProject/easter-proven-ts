interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
export function make(): Tree { return { value: 1, children: [] }; }
export function grow(tree: Tree): void { tree.children.push({ value: 2, children: [] }); }
export function sum(tree: Tree, seen: (one: Tree) => void): number { let sum = 0; const open: Tree[] = [tree]; while (open.length > 0) { const node = open.pop(); if (node === undefined) { break; } sum += node.value; seen(node); open.push(...node.children); } return sum; }
