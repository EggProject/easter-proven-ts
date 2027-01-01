interface Item { readonly value: number; readonly kids: readonly Item[] }
function f(item: Item): number { let n = 0; const stack: (Item | undefined)[] = [item, undefined]; while (stack.length > 0) { const one = stack.pop(); if (one !== undefined) { n++; } else { stack.push(undefined); } } return n; }
export function run(): number { return f({ value: 1, kids: [{ value: 2, kids: [] }] }); }
