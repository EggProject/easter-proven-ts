import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function logged<This, Arguments extends unknown[], Result>(
  method: (this: This, ...values: Arguments) => Result,
  _context: ClassMethodDecoratorContext,
): (this: This, ...values: Arguments) => Result {
  return method;
}

export class Pricing {
  @logged
  price(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return amount / 2;
  }

  @logged
  priceWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return amount - 1;
  }
}
