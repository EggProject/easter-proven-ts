// The pattern has a match of its own.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function matched(name: string): PositiveOrZeroNumber {
  const pattern = /a/u;
  pattern[Symbol.match] = (): RegExpMatchArray => ({ length: -1 }) as unknown as RegExpMatchArray;
  const found = name.match(pattern);
  return found === null ? 0 : found.length;
}
