import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function kept<Type>(value: Type): Type {
  return value;
}
const tools = [kept<Item>];
const twoTools = [kept<Item>, kept<{ price: number }>];
const plainTools = [kept<{ price: number }>];

export function called(): void {
  plainTools[0]?.({ price: -1 });
}
export function calledWrong(): void {
  tools[0]?.({ price: -1 });
}
export function calledOneOfTwoWrong(): void {
  twoTools[0]?.({ price: -1 });
}
