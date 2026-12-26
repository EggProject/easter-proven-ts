import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
interface Logger {
  info(message: string, data?: unknown): void;
}
declare const logger: Logger;
class Prices {
  private readonly logger: Logger;
  constructor(logger: Logger) {
    this.logger = logger;
  }
  total(item: Item): number {
    this.logger.info("total");
    return item.price * 2;
  }
}
class Orders {
  private readonly prices: Prices;
  private readonly logger: Logger;
  constructor(prices: Prices, logger: Logger) {
    this.prices = prices;
    this.logger = logger;
  }
  price(item: Item): number {
    this.logger.info("price");
    return this.prices.total(item);
  }
}
export function orders(): Orders {
  return new Orders(new Prices(logger), logger);
}
