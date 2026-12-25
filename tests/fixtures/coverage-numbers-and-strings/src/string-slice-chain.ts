import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastTwenty(text: string): PositiveOrZeroNumber {
  let rest = text;
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  return 20 - rest.length;
}
export function lastTwentyWrong(text: string): PositiveOrZeroNumber {
  let rest = text;
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  rest = rest.slice(-20);
  return 19 - rest.length;
}
