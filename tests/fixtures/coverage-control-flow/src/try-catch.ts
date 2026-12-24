import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function parse(text: string): PositiveOrZeroNumber {
  if (text === "") {
    throw new RangeError("empty");
  }
  return 1;
}
export function parsed(text: string): PositiveOrZeroNumber {
  try {
    return parse(text);
  } catch {
    return 0;
  }
}
export function parsedWrong(text: string): PositiveOrZeroNumber {
  try {
    return parse(text);
  } catch {
    return -1;
  }
}
