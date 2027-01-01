interface Item { readonly value: number; readonly kids: readonly Item[] }
function f(item: Item): number { let n = 0; const stack: (Item | undefined)[] = [item]; while (stack.length > 0) { const one = stack.pop(); try { if (one === undefined) { throw new Error("none"); } n++; } catch { n++; } stack.push(undefined); } return n; }
export function run(): number { return f({ value: 1, kids: [{ value: 2, kids: [] }] }); }
