// Math is replaced by a decorated object.
const all: number[] = [1];
function adding(
  _target: ClassAccessorDecoratorTarget<Item, number>,
  _context: ClassAccessorDecoratorContext,
): ClassAccessorDecoratorResult<Item, number> {
  return {
    get: (): number => {
      all.push(1);
      return 1;
    },
  };
}
class Item {
  @adding accessor PI: number = 1;
}
(globalThis as unknown as { Math: Item }).Math = new Item();
function read(from: readonly number[]): number {
  let last = 0;
  for (const value of from) {
    last = Math.PI + value;
  }
  return last;
}
export function f(): number {
  return read(all);
}
