interface Tree { readonly value: number; readonly children: readonly Tree[] }
function kidsOf(tree: Tree): readonly Tree[] { return tree.children.filter((child: Tree): boolean => child.value > 0); }
export function walk(tree: Tree): number { let sum = tree.value; const kids = kidsOf(tree); for (const kid of kids) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
