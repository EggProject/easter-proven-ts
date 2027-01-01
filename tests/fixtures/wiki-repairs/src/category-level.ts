import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

interface Category {
  readonly name: string;
  readonly parent: Category | undefined;
}

export function levelOf(category: Category, limit: PositiveOrZeroInteger): number {
  if (category.parent === undefined) {
    return 0;
  }
  if (limit === 0) {
    throw new RangeError("The categories go on above the limit.");
  }
  return levelOf(category.parent, limit - 1) + 1;
}
