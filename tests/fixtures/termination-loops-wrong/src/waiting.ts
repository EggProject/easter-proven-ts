import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Part {
  readonly done: boolean;
}

export async function readUntilDone(read: () => Promise<Part>): Promise<PositiveOrZeroNumber> {
  for (;;) {
    const part = await read();
    if (part.done) {
      return 1;
    }
  }
}

export async function pollExternal(isReady: () => Promise<boolean>): Promise<PositiveOrZeroNumber> {
  while (!(await isReady())) {}
  return 1;
}

export async function forAwait(source: AsyncIterable<number>): Promise<PositiveOrZeroNumber> {
  for await (const item of source) {
  }
  return 1;
}

function attempt(): PositiveOrZeroNumber {
  throw new Error("refused");
}

export function retryForever(): PositiveOrZeroNumber {
  for (;;) {
    try {
      return attempt();
    } catch {
      // The next round tries it again.
    }
  }
}

let ready: boolean = false;

export function set(): void {
  ready = true;
}

export function waitForVariable(): PositiveOrZeroNumber {
  while (!ready) {}
  return 1;
}

export function randomLoop(): PositiveOrZeroNumber {
  while (Math.random() < 0.5) {}
  return 1;
}

export async function asyncLoop(): Promise<void> {
  for (;;) {
    await Promise.resolve();
  }
}

// Whoever gave the list can add to it while the loop waits: the emitted code counts that.
export async function growsWhileWaiting(
  values: readonly number[],
  store: (value: number) => Promise<void>,
): Promise<PositiveOrZeroNumber> {
  for (const value of values) {
    await store(value);
  }
  return 1;
}

export async function growsWhileWaitingByIndex(
  values: readonly number[],
  store: (value: number) => Promise<void>,
): Promise<PositiveOrZeroNumber> {
  for (let index = 0; index < values.length; index++) {
    await store(index);
  }
  return 1;
}
