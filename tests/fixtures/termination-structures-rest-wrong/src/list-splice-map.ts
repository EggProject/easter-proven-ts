interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const kids: Tree[] = [...tree.children]; kids.splice(0, 0, tree); return kids.map((kid: Tree): number => walk(kid)).reduce((all: number, one: number): number => all + one, sum); }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }], left: { value: 5, children: [] } }); }
