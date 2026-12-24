import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function read(): PositiveOrZeroNumber {
  const { proxy, revoke } = Proxy.revocable({ price: 1 }, {});
  const price = proxy.price;
  revoke();
  return price;
}
