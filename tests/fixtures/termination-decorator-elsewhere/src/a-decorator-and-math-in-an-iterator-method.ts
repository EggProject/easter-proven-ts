// A decorator and math in an iterator method.
function lowered(
  _target: ClassAccessorDecoratorTarget<Item, number>,
  _context: ClassAccessorDecoratorContext,
): ClassAccessorDecoratorResult<Item, number> {
  return { get: (): number => -1 };
}
export class Item {
  @lowered accessor price: number = 1;
}
export function reduced(prices: readonly number[]): number {
  return prices
    .values()
    .reduce((found: number, price: number): number => Math.max(found, price), 0);
}
