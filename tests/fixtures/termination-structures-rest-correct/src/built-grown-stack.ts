interface Tree { readonly value: number; readonly kids: Tree[]; after?: Tree }
export function run(): number { const tree: Tree = { value: 1, kids: [] }; tree.kids.push({ value: 2, kids: [] }); let sum = 0; const open: Tree[] = [tree]; while (open.length > 0) { const node = open.pop(); if (node === undefined) { break; } sum += node.value; open.push(...node.kids); } return sum; }
