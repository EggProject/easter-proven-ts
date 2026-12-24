import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function read(): Promise<PositiveOrZeroNumber> {
  const source: PromiseLike<PositiveOrZeroNumber> = {
    then: ((resolved: (value: number) => void): void => resolved(1)) as unknown as PromiseLike<PositiveOrZeroNumber>["then"],
  };
  return await source;
}
