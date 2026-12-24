import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { read } from "../vendor/names-package";
import { readExcluded } from "../vendor/excluded-package";
import { readSource } from "../vendor/source-package";

export function readField(): PositiveOrZeroNumber {
  return read()["\u{1F600}"];
}

export function readGuarded(): PositiveOrZeroNumber {
  const price = readExcluded()["\u{1F601}"] + readSource();
  return price >= 0 && price < Infinity ? price : 0;
}
