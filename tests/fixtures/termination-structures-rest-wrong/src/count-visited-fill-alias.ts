interface Tree { readonly value: number; readonly children: readonly Tree[] }
function f(tree: Tree): number { const seen = new Set<Tree>(); const all: Tree[] = [tree]; const same = all.fill(tree); let n = 0; while (all.length > 0) { const one = all.pop(); if (one === undefined || seen.has(one)) { continue; } seen.add(one); n++; all.push(...one.children); same.push({ value: 1, children: [] }); } return n; }
export function run(): number { return f({ value: 1, children: [{ value: 2, children: [] }] }); }
