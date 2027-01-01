interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; let kids: Tree[] = tree.children; kids = kids.flatMap((kid: Tree): Tree[] => kid.children); for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [] }], left: { value: 5, children: [] } }); }
