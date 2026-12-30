import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

namespace Own {
  export type NoInfer<Value> = intrinsic;
}

export function notInferredByAnOwnType(): Own.NoInfer<Item> {
  return { price: 1 };
}

export function notInferredByAnOwnTypeWrong(): Own.NoInfer<Item> {
  return { price: -1 };
}
