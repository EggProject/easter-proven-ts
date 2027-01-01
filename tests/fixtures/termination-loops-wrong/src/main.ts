import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function asIssue(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let count = 0;
  while (count < 1) {
    count = count + 0;
  }
  return amount;
}

export function noCondition(): void {
  for (;;) {}
}

export function typeNever(): never {
  for (;;) {}
}

export function doWhile(): PositiveOrZeroNumber {
  let count = 0;
  do {
    count = 0;
  } while (count < 1);
  return 1;
}

export function continueSkips(limit: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let index = 0;
  while (index < limit) {
    if (index === 2) {
      continue;
    }
    index = index + 1;
  }
  return 1;
}

export function wrongDirection(): PositiveOrZeroNumber {
  for (let index = 0; index < 10; index--) {}
  return 1;
}

export function wrongAfterEndless(): PositiveOrZeroNumber {
  let count = 0;
  while (count < 1) {
    count = count + 0;
  }
  return count < 1 ? -1 : 1;
}

export function textUnchanged(): PositiveOrZeroNumber {
  let text = "abc";
  while (text.length > 0) {
    text = text.slice(0);
  }
  return 1;
}
