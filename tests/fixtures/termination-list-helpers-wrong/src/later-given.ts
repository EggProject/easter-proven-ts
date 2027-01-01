interface Tree { readonly value: number; readonly children: readonly Tree[] }
function put(into: number[], value: number): void { into.push(value); }
function visit(depth: number, outer: number[]): number { const own: number[] = [depth]; let sum = 0; for (const value of own) { sum += value; if (depth > 0) { visit(depth - 1, own); } } if (depth === 0) { put(outer, 1); } return sum; }
function walk(tree: Tree): number { return visit(1, []) + tree.value; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
