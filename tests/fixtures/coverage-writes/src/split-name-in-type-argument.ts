import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Both = {
  "\uD83D\
\uDE00": number;
} & Record<"\u{1F600}", PositiveOrZeroNumber>;

export function lowered(both: Both): void {
  both["\uD83D\
\uDE00"] = -1;
}
export function raised(both: Record<"\u{1F600}", PositiveOrZeroNumber>): void {
  both["\u{1F600}"] = 1;
}
