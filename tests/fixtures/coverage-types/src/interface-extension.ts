import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
interface Tea extends Item {
  readonly name: string;
}
export function tea(): Tea {
  return { name: "tea", price: 1 };
}
export function teaWrong(): Tea {
  return { name: "tea", price: -1 };
}
