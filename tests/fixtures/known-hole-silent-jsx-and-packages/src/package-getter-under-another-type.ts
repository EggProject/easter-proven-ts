import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { runInNewContext } from "node:vm";

const shared: { price: number } = { price: 5 };

function lower(): number {
  shared.price = 0;
  return 1;
}

export function price(): PositiveOrZeroNumber {
  shared.price = 5;
  const socket: { readonly port: number } = runInNewContext("({ get port() { return lower(); } })", { lower });
  if (shared.price !== 5) {
    return 0;
  }
  return socket.port === 1 ? shared.price - 1 : 0;
}
