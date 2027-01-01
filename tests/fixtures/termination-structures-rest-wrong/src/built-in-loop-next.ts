interface Tree { readonly value: number; readonly children: Tree[]; next?: Tree }
export function run(): number { let sum = 0; let node: Tree | undefined = { value: 1, children: [] }; while (node !== undefined) { sum += node.value; node.next = { value: 2, children: [] }; node = node.next; } return sum; }
