interface Item { readonly value: number; readonly kidsOf26: readonly Item[] }
function f(item: Item): number { let n = 0; const stack: (Item | undefined)[] = [item]; while (stack.length > 0) { const one = stack.pop(); stack.push(...(one === undefined ? [] : one.kidsOf26), undefined); } return n; }
export function run(): number { return f({ value: 1, kidsOf26: [{ value: 2, kidsOf26: [] }] }); }
