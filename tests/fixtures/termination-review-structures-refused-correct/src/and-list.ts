interface Item { readonly value: number; readonly kids?: readonly Item[] }
export function names(item: Item): string { const kids = item.kids && item.kids.map((one: Item): string => names(one)); return kids === undefined ? "-" : kids.join(","); }
export function run(): string { return names({ value: 1, kids: [{ value: 2 }] }); }
