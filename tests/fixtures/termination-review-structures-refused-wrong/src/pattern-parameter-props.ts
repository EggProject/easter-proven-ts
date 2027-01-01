interface Tree { readonly value: number; readonly childrenOf43: readonly Tree[] }
function walk({ tree }: { tree: Tree }): number { let sum = tree.value; for (const child of tree.childrenOf43) { sum = walk({ tree }) + child.value; } return sum; }
export function run(): number { return walk({ tree: { value: 1, childrenOf43: [{ value: 2, childrenOf43: [] }] } }); }
