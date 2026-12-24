import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { read } from "../vendor/literal-package";
import { readComment } from "../vendor/comment-package";
import { readExcluded } from "../vendor/excluded-package";

export function readField(): PositiveOrZeroNumber {
  return read()["\uD800"];
}

export function readOther(): PositiveOrZeroNumber {
  return readComment().price;
}

export function readGuarded(): PositiveOrZeroNumber {
  const price = readExcluded();
  return price >= 0 && price < Infinity ? price : 0;
}
