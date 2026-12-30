interface Tree { readonly value: number; children: Tree[] }
export function walk(tree: Tree): number { let sum = 0; const queue: Tree[] = [tree]; for (let index = 0; index < queue.length; index++) { const node = queue[index]; if (node === undefined) { break; } sum += node.value; queue.push(...node.children); if (index > 1) { index = 0; } } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [] }, { value: 4, children: [{ value: 5, children: [] }] }] }); }
