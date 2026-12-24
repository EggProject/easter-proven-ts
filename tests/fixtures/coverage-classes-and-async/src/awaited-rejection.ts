import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function failing(): Promise<PositiveOrZeroNumber> {
  throw new Error("missing");
}
export async function read(): Promise<PositiveOrZeroNumber> {
  try {
    return await failing();
  } catch {
    return 1;
  }
}
export async function readWrong(): Promise<PositiveOrZeroNumber> {
  try {
    return await failing();
  } catch {
    return -1;
  }
}
