interface Tree { readonly value: number; readonly children: readonly Tree[] }
function visit(depth: number, outer: number[]): number { const own: number[] = [depth]; if (depth === 0) { outer.push(1); } let sum = 0; for (const value of own) { sum += value; if (depth > 0) { visit(depth - 1, own); } } return sum; }
function walk(tree: Tree): number { return visit(1, []) + tree.value; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
