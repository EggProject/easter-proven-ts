interface Item { readonly value: number; readonly kidsOf25: readonly Item[] }
function f(item: Item): number { let n = 0; let level: (Item | undefined)[] = [item]; while (level.length > 0) { const last: readonly (Item | undefined)[] = level; level = [...last.flatMap((one: Item | undefined): readonly Item[] => { if (one === undefined) { return []; } return one.kidsOf25; }), undefined]; } return n; }
export function run(): number { return f({ value: 1, kidsOf25: [{ value: 2, kidsOf25: [] }] }); }
