import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Part {
  readonly done: boolean;
}

export async function readAtMost(
  read: () => Promise<Part>,
  attempts: PositiveOrZeroInteger,
): Promise<PositiveOrZeroNumber> {
  for (let attempt = 0; attempt < attempts; attempt++) {
    const part = await read();
    if (part.done) {
      return 1;
    }
  }
  return 0;
}

function attempt(): PositiveOrZeroNumber {
  throw new Error("refused");
}

export function retryThreeTimes(): PositiveOrZeroNumber {
  for (let count = 0; count < 3; count++) {
    try {
      return attempt();
    } catch {
      // The next round tries it again.
    }
  }
  return 0;
}

export async function storesCopy(
  values: readonly number[],
  store: (value: number) => Promise<void>,
): Promise<PositiveOrZeroNumber> {
  const own = [...values];
  for (const value of own) {
    await store(value);
  }
  return 1;
}

let ready: boolean = false;

export function set(): void {
  ready = true;
}

export function looksThreeTimes(): PositiveOrZeroNumber {
  for (let count = 0; count < 3; count++) {
    if (ready) {
      return 1;
    }
  }
  return 0;
}
