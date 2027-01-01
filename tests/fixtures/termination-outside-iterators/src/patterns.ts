// Patterns with a rest element, which read an iterator to its end.
export function rest(values: readonly number[]): number { const [first, ...others] = values; return others.length; }
export function parameter([first, ...others]: readonly number[]): number { return others.length; }
export const arrow = ([first, ...others]: readonly number[]): number => others.length;
export function nested(order: { readonly items: readonly number[] }): number { const { items: [first, ...others] } = order; return others.length; }
export function nestedParameter({ items: [first, ...others] }: { readonly items: readonly number[] }): number { return others.length; }
export function inLoop(lists: readonly (readonly number[])[]): number { let last = 0; for (const [first, ...others] of lists) { last = others.length; } return last; }
export function assigned(values: readonly number[]): number { let first: number | undefined = 0; let others: number[] = []; [first, ...others] = values; return others.length; }
export function assignedNested(order: { items: number[] }): number { let first: number | undefined = 0; let others: number[] = []; ({ items: [first, ...others] } = order); return others.length; }
export function defaultNested(order: { items?: number[] }): number { let first: number | undefined = 0; let others: number[] = []; ({ items: [first, ...others] = [0] } = order); return others.length; }
export function listNested(lists: number[][]): number { let first: number | undefined = 0; let others: number[] = []; [[first, ...others] = [0]] = lists; return others.length; }
export function bindingDefault({ items: [first, ...others] = [] }: { readonly items?: readonly number[] }): number { return others.length; }
export function parameterDefault([first, ...others]: readonly number[] = [], second: number = 1): number { return others.length + second; }
export function trailing(
  [first, ...others]: readonly number[],
): number { return others.length; }
export function usedAssignment(values: number[]): number { let first: number | undefined = 0; let others: number[] = []; const all = ([first, ...others] = values); return all === values ? others.length : -1; }
export function twoPatterns([a, ...b]: readonly number[], [c, ...d]: readonly number[]): number { return b.length + d.length; }
export function twoNested(order: { readonly first: readonly number[]; readonly second: readonly number[] }): number { const { first: [a, ...b], second: [c, ...d] } = order; return b.length + d.length; }
export function deep(order: { readonly inner: { readonly items: readonly number[] } }): number { const { inner: { items: [a, ...b] } } = order; return b.length; }
export function patternInPattern(lists: readonly (readonly number[])[]): number { const [[a, ...b], ...rest] = lists; return b.length + rest.length; }
export function restPattern(...[first, ...others]: readonly number[]): number { return others.length; }
export function runningDefault(values: readonly (number | undefined)[]): number { const [first = Math.random(), ...others] = values; return others.length; }
export function memberTarget(values: number[]): number { const holder: { a: number | undefined; b: number[] } = { a: 0, b: [] }; [holder.a, ...holder.b] = values; return holder.b.length; }
export class Box { public readonly count: number; public constructor([first, ...others]: readonly number[]) { this.count = others.length; } public add([first, ...others]: readonly number[]): number { return others.length; } }
export function box(values: readonly number[]): number { return new Box(values).count + new Box(values).add(values); }
export function loopAssign(lists: number[][]): number { let last = 0; let a: number | undefined = 0; let b: number[] = []; for ([a, ...b] of lists) { last = b.length; } return last; }
export class Kept {
  private count = 0;
  public set items([first, ...others]: readonly number[]) {
    this.count = others.length;
  }
  public size(): number {
    return this.count;
  }
}
export function further([first, ...others]: readonly number[], ...more: readonly number[]): number {
  return others.length + more.length;
}
export const furtherArrow = (
  [first, ...others]: readonly number[],
  { items: [a, ...b] }: { readonly items: readonly number[] },
  ...more: readonly number[]
): number => others.length + b.length + more.length;
type Whole = import("@easter-proven-ts/types").PositiveInteger;
export function chosenDefault(
  [first, ...others]: readonly Whole[],
  factor: Whole,
  added: number = factor === 2 ? 4 : 5,
): number {
  return others.length + added;
}
