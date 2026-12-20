import type { NonNegative } from "@ts-contracts/types";

export function sum(xs: NonNegative[]): NonNegative {
  return 0;
}

export async function later(x: NonNegative): Promise<NonNegative> {
  return x;
}
