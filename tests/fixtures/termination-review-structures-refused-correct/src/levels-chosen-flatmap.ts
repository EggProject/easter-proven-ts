interface Item { readonly value: number; readonly kids: readonly Item[] }
function f(item: Item): number { let n = 0; let level: readonly Item[] = [item]; while (level.length > 0) { n++; level = level.flatMap((one: Item): readonly Item[] => one.value > 0 ? one.kids : []); } return n; }
export function run(): number { return f({ value: 1, kids: [{ value: 2, kids: [] }] }); }
