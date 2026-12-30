interface Tree { readonly value: number; children: Tree[] }
export function walk(tree: Tree): number { let sum = 0; const queue: Tree[] = [tree]; for (let index = 0; index < queue.length; index++) { const node = queue[index]; if (node === undefined) { break; } sum += node.value; queue.push(...node.children); } return sum; }
export function run(): number { const tree: Tree = { value: 1, children: [] }; tree.children.push(tree); return walk(tree); }
