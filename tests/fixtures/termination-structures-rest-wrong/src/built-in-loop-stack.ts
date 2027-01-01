interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
export function run(): number { let sum = 0; const open: Tree[] = [{ value: 1, children: [] }]; while (open.length > 0) { const node = open.pop(); if (node === undefined) { break; } sum += node.value; node.children.push({ value: 2, children: [] }); open.push(...node.children); } return sum; }
