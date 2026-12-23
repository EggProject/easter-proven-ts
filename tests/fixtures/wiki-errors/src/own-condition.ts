import type { Contract } from "../../../../packages/types/internal";

type Age = Contract<number, "value >= 0 && value <= 150">;

export function isAdult(age: Age): boolean {
  return age >= 18;
}
