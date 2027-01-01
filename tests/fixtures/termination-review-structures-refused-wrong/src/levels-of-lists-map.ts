interface Item { readonly value: number; readonly kidsOf24: readonly Item[] }
function f(item: Item): number { let n = 0; let level: (readonly Item[])[] = [[item]]; while (level.length > 0) { level = level.map((list: readonly Item[]): readonly Item[] => { const first = list[0]; if (first === undefined) { return []; } return first.kidsOf24; }); } return n; }
export function run(): number { return f({ value: 1, kidsOf24: [{ value: 2, kidsOf24: [] }] }); }
