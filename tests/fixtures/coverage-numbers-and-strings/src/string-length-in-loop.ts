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

export function lengthenedLabel(): PositiveOrZeroNumber {
  let label = "abc";
  let count = 0;
  while (label.length > 2 && count < 10) {
    label += "x";
    count += 1;
  }
  return label.length > 2 ? 1 : -1;
}

export function lengthenedLabelWrong(): PositiveOrZeroNumber {
  let label = "a";
  while (label.length < 3) {
    label += "a";
  }
  return 2 - label.length;
}
