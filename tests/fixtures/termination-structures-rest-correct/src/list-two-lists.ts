interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
export function walk(tree: Tree): number { let sum = tree.value; const even: Tree[] = []; const odd: Tree[] = []; for (const child of tree.children) { if (child.value % 2 === 0) { even.push(child); } else { odd.push(child); } } odd.push(...even); for (const kid of odd) { sum += walk(kid); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [] }], left: { value: 5, children: [] } }); }
