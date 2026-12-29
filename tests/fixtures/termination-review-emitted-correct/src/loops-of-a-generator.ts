function* read(list: ReadonlySet<number>): Generator<number, void> { for (const x of list) { if (x > 3) { yield x; } } let i = 0; while (i < 3) { i += 1; yield i; } }
export const all = (list: ReadonlySet<number>): number[] => [...read(list)];
export default { all };
