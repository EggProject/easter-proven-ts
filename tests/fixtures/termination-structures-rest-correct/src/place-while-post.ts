interface Tree { readonly value: number; children: Tree[] }
export function walk(tree: Tree): number { let sum = 0; const queue: Tree[] = [tree]; let index = 0; while (index < queue.length) { const node = queue[index++]; if (node !== undefined) { sum += node.value; queue.push(...node.children); } } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] }); }
