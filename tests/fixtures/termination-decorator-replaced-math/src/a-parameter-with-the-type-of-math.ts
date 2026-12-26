// A parameter with the type of Math.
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
function read(from: readonly number[], tool: Pick<Math, "PI">): number {
  let last = 0;
  for (const value of from) {
    last = tool.PI + value;
  }
  return last;
}
export function f(): number {
  return read(all, new Item());
}
