import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Resource extends Disposable {
  readonly price: PositiveOrZeroNumber;
}
export function largest(resources: readonly Resource[]): PositiveOrZeroNumber {
  let found = 0;
  for (using resource of resources) {
    found = resource.price;
  }
  return found;
}
export function largestWrong(resources: readonly Resource[]): PositiveOrZeroNumber {
  let found = 0;
  for (using resource of resources) {
    found = resource.price - 1;
  }
  return found;
}
