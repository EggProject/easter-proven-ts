import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function restAfterLoop(text: string): PositiveOrZeroNumber {
  let reached = 0;
  while (reached < text.length) {
    reached = text.length;
  }
  return text.length - reached;
}

export function restAfterLoopWrong(text: string): PositiveOrZeroNumber {
  let reached = 0;
  while (reached < text.length) {
    reached = text.length;
  }
  return reached - text.length - 1;
}
