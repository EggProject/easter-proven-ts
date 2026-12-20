import type { NonNegative } from "@ts-contracts/types";

export function sum(values: NonNegative[]): NonNegative {
  return 0;
}

export async function later(value: NonNegative): Promise<NonNegative> {
  return value;
}
