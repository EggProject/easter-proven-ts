// The program itself puts an object that is no list behind the type of one: the check at the entry stops it before the loop reads its length.
interface Holder<Value> {
  readonly items: readonly Value[];
}
class Odd implements ReadonlyArray<number> {
  [position: number]: number;
  readonly length: number = Infinity;
}
interface Odd extends ReadonlyArray<number> {}
export function walk(from: Holder<number>): number {
  let count = 0;
  for (let index = 0; index < from.items.length; index++) {
    count += 1;
  }
  return count;
}
export const probe = (): number => walk({ items: new Odd() });

export default { probe };
