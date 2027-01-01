import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function spin(): PositiveOrZeroNumber {
  for (;;) {
    // never returns
  }
}

export function counted(rounds: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let done = 0;
  while (done < rounds) {
    done++;
  }
  return done;
}

export function countedWrong(rounds: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let done = 0;
  while (done < rounds) {
    // forgets done++
  }
  return done;
}
