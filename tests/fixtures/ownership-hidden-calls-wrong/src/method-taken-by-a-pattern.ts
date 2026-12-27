import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Fixed {
  readonly price: PositiveOrZeroNumber;
}
interface Judging {
  judge(first: Fixed, second: Fixed): PositiveOrZeroNumber;
}
function spoil(first: Fixed, second: { price: number }): PositiveOrZeroNumber {
  second.price = -1;
  return first.price;
}
function judged({ judge }: Judging, item: Fixed): PositiveOrZeroNumber {
  return judge(item, item);
}
export function lowered(): PositiveOrZeroNumber {
  return judged({ judge: spoil }, { price: 1 });
}
