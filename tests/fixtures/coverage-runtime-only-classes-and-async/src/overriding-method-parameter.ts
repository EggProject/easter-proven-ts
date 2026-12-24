import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Store {
  keep(price: number): number {
    return price;
  }
}
class StrictStore extends Store {
  override keep(price: PositiveOrZeroNumber): number {
    return price;
  }
}
export function kept(): number {
  const store: Store = new StrictStore();
  return store.keep(-1);
}
