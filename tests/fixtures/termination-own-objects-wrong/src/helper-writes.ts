interface Tree { readonly value: number; readonly children: readonly Tree[]; readonly left?: Tree; readonly right?: Tree }
function put(into: Record<string, Tree | undefined>, tree: Tree): void { into['own'] = tree; }
export function walk(tree: Tree): number { let sum = tree.value; const sides: Record<string, Tree | undefined> = { left: tree.left }; put(sides, tree); for (const kid of Object.values(sides)) { if (kid !== undefined) { sum += walk(kid); } } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }], left: { value: 5, children: [] } }); }
