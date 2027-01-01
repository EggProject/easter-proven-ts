interface Item { readonly value: number; readonly kidsOf23: readonly Item[] }
function f(item: Item): number { let n = 0; let level: (Item | undefined)[] = [item]; while (level.length > 0) { level = level.map((one: Item | undefined): Item | undefined => { if (one === undefined) { return undefined; } return one.kidsOf23[0]; }); } return n; }
export function run(): number { return f({ value: 1, kidsOf23: [{ value: 2, kidsOf23: [] }] }); }
