import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { runInNewContext } from "node:vm";

const shared: { price: number } = { price: 5 };

function lower(): number {
  shared.price = 0;
  return 1;
}

export function price(): number {
  shared.price = 5;
  const socket: { readonly opened: number } = runInNewContext("({ get opened() { return lower(); } })", { lower });
  if (shared.price !== 5) {
    return 0;
  }
  const item: { price: PositiveOrZeroNumber } = { price: socket.opened === 1 ? shared.price - 1 : 0 };
  return item.price;
}
