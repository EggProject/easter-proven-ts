// Loops and iterators of a value that an object of another program can stand behind.
// The object gives elements without an end: the emitted code counts the steps.
export function rounds(values: readonly number[]): number { let last = 0; for (const value of values) { last = value; } return last; }
export function made(values: ReadonlySet<number>): number { const all = values.values(); return [...all].length; }
export function madeLoop(values: ReadonlySet<number>): number { const all = values.values(); let last = 0; for (const value of all) { last = value; } return last; }
export function bytes(values: Uint8Array): number { let last = 0; for (const value of values) { last = value; } return last; }
export function text(value: unknown): string { const read = value as string; let last = ""; for (const letter of read) { last = letter; } return last; }
export function choice(flag: boolean, values: readonly number[], others: readonly number[]): number { return [...(flag ? values : others)].length; }
export function orNone(values: readonly number[] | undefined): number { return [...(values ?? [])].length; }
export function keys(values: ReadonlyMap<number, number>): number { return [...values.keys()].length; }
export function* passed(values: readonly number[]): Generator<number, void> { yield* values; }
export function passedRead(values: readonly number[]): number { return [...passed(values)].length; }
export function* each(values: readonly number[]): Generator<number, void> { for (const value of values) { yield value; } }
export function eachRead(values: readonly number[]): number { let last = 0; for (const value of each(values)) { last = value; } return last; }
export function forEachSet(values: ReadonlySet<number>): number { let last = 0; values.forEach((value: number): void => { last = value; }); return last; }
export function each2(values: readonly number[]): number { let last = 0; values.forEach((value: number): void => { last = value; }); return last; }
export function entriesLoop(values: ReadonlyMap<string, number>): number { let last = 0; for (const [key, value] of values.entries()) { last = value; } return last; }
export function loopBare(lists: readonly (readonly number[])[]): number { let last = 0; for (const [a, ...b] of lists) last = b.length; return last; }
export function optionalEach(values: ReadonlySet<number> | undefined): number { let last = 0; values?.forEach((value: number): void => { last = value; }); return last; }
export function optionalChain(values: ReadonlySet<number> | undefined): number { return [...(values?.values() ?? [])].length; }
export function optionalLong(values: ReadonlySet<number> | undefined): number { return values?.values().toArray().length ?? 0; }
export function toArray(values: ReadonlySet<number>): number { return values.values().toArray().length; }
export function lazy(values: ReadonlySet<number>): number { return values.values().map((value: number): number => value).toArray().length; }
export function limited(values: ReadonlySet<number>): number { return [...values.values().take(3)].length; }
export function joined(values: ReadonlySet<number>): number { return values.values().reduce((sum: number, value: number): number => value, 0); }
export function some(values: ReadonlySet<number>): boolean { return values.values().some((value: number): boolean => value === 0); }
export function restOnly(...values: readonly number[]): number { let last = 0; for (const value of values) { last = value; } return last + [...values].length; }
export function own(): number { let last = 0; for (const value of [1, 2, 3]) { last = value; } return last + [...new Set([1, 2])].length; }
export const constant: readonly number[] = [1, 2];
export function reads(): number { return [...constant].length; }
export function withoutSemicolon(values: readonly number[]): number {
  for (const value of values) if (value > 3) return value
  return 0;
}
