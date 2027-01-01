interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { const all: (Tree | undefined)[] = [undefined]; const same = all.fill(tree); let n = 0; while (all.length > 0) { const one = all.pop(); n++; if (one !== undefined) { all.push(...one.children); } same.push(undefined); } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [] }] }); }
