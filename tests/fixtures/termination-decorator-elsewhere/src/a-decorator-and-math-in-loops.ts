// A decorator and math in loops.
function lowered(
  _target: ClassAccessorDecoratorTarget<Item, number>,
  _context: ClassAccessorDecoratorContext,
): ClassAccessorDecoratorResult<Item, number> {
  return { get: (): number => -1 };
}
export class Item {
  @lowered accessor price: number = 1;
}
export function first(prices: readonly number[]): number {
  let found = 0;
  for (const price of prices) {
    found = Math.max(found, price);
  }
  return found;
}
export function second(prices: readonly number[]): number {
  let found = 0;
  for (let index = 0; index < prices.length; index++) {
    found = Math.max(found, prices[index] ?? 0);
  }
  return found;
}
