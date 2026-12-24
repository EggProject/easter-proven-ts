import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Named {
  readonly "\uD83D\
\uDE00": PositiveOrZeroNumber;
  readonly "\u{1F600}": number;
}

export function make(): Named {
  return { "\uD83D\
\uDE00": -1, "\u{1F600}": -1 };
}

export function take(named: Named): boolean {
  return named !== undefined;
}

interface Base {
  readonly "\uD83D\
\uDE00": PositiveOrZeroNumber;
}

export interface Derived extends Base {
  readonly "\u{1F600}": number;
}

type Twice = {
  "\u{1F600}": PositiveOrZeroNumber;
  "\uD83D\
\uDE00": number;
};

export function writeElement(twice: Twice): PositiveOrZeroNumber {
  twice["\uD83D\
\uDE00"] = -1;
  const price: PositiveOrZeroNumber = twice["\u{1F600}"];
  return price;
}

export type Both = { "\u{1F600}"?: PositiveOrZeroNumber } & {
  ["\uD83D\
\uDE00"]?: number;
};

export class Price {
  public readonly "\u{1F600}": PositiveOrZeroNumber = 1;
  public "\uD83D\
\uDE00"(): number {
    return -1;
  }
}

export function destructure(twice: Twice): number {
  const { "\uD83D\
\uDE00": price } = twice;
  return price;
}

export function readTemplate(twice: Twice): number {
  return twice[`\uD83D\
\uDE00`];
}

export function readParentheses(twice: Twice): number {
  return twice[("\uD83D\
\uDE00")];
}
