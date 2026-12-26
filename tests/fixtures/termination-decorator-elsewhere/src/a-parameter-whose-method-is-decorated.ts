// A parameter whose method is decorated.
const all: number[] = [1];
function adding(
  _target: ClassAccessorDecoratorTarget<Item, () => number>,
  _context: ClassAccessorDecoratorContext,
): ClassAccessorDecoratorResult<Item, () => number> {
  return {
    get: (): (() => number) => {
      all.push(1);
      return (): number => 1;
    },
  };
}
class Item {
  @adding accessor random: () => number = (): number => 1;
}
function read(from: readonly number[], tool: { random(): number }): number {
  let last = 0;
  for (const value of from) {
    last = tool.random() + value;
  }
  return last;
}
export function f(): number {
  return read(all, new Item());
}
