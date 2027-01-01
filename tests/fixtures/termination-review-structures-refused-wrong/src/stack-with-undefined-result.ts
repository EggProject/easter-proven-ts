interface Item { readonly value: number; readonly kidsOf27: readonly Item[] }
function f(item: Item): number { let n = 0; const stack: (Item | undefined)[] = [item]; while (stack.length > 0) { const one = stack.pop(); stack.push(...[1].map((): Item | undefined => { if (one === undefined) { return undefined; } return one.kidsOf27[0]; })); } return n; }
export function run(): number { return f({ value: 1, kidsOf27: [{ value: 2, kidsOf27: [] }] }); }
