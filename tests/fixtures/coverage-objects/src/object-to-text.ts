import type { NonEmptyString } from "@easter-proven-ts/types";

export function printed(): NonEmptyString {
  const item: object = { price: 1 };
  return item.toString() + item.toLocaleString() + String(item.valueOf() === item);
}
