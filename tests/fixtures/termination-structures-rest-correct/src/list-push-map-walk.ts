interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
export function walk(tree: Tree): number { const kids: Tree[] = []; for (const child of tree.children) { kids.push(child); } return kids.map((kid: Tree): number => walk(kid)).reduce((all: number, one: number): number => all + one, tree.value); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
