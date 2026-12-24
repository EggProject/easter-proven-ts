import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function read(): Promise<PositiveOrZeroNumber> {
  await using resource = {
    price: 1,
    async [Symbol.asyncDispose](): Promise<void> {},
  };
  return resource.price;
}
