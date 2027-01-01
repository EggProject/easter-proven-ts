// The pattern gives a value with a length of its own.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
class Own extends RegExp { override exec(_text: string): RegExpExecArray | null { return { length: -1, 0: "a", index: 0 } as unknown as RegExpExecArray; } }
export function matched(name: string, pattern: RegExp): PositiveOrZeroNumber { const found = name.match(pattern); return found === null ? 0 : found.length; }
export function use(): PositiveOrZeroNumber { return matched("a", new Own("a")); }
