interface Tree { readonly value: number; children: Tree[] }
function walk(queue: Tree[], turn: () => void): number { let sum = 0; for (let index = 0; index < queue.length; index++) { const node = queue[index]; if (node === undefined) { break; } sum += 1; queue.push(...node.children); turn(); } return sum; }
export function run(): number { const list: Tree[] = [{ value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }, { value: 3, children: [] }] }, { value: 4, children: [] }] }]; return walk(list, (): void => { list.reverse(); }); }
