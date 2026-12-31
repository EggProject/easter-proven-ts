interface Tree { readonly value: number; readonly children: readonly Tree[] }
function visit(depth: number, add: () => void): number { const own: number[] = [depth]; if (depth === 0) { add(); } let sum = 0; for (const value of own) { sum += value; if (depth > 0) { visit(depth - 1, (): void => { own.push(1); }); } } return sum; }
function walk(tree: Tree): number { return visit(1, (): void => {}) + tree.value; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }, { value: 3, children: [{ value: 4, children: [] }] }] }); }
