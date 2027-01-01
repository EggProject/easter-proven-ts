interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(trees: Tree[]): number { const held: Tree[][] = []; for (const tree of trees) { const stack: Tree[] = [tree]; while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { break; } stack.push(...node.children); } held.push(stack); } let sum = 0; for (const one of held) { sum += one.length; } return sum; }
export function run(): number { return f([{ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }]); }
