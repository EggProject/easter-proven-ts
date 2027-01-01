import { runForever } from "@easter-proven-ts/types";
import * as library from "@easter-proven-ts/types";
import { repeat, runForever as passedOn } from "./passed-on";

// Between two rounds of each of these no timer gets its turn.
export async function emptyRound(): Promise<void> {
  await runForever(async (): Promise<void> => {});
}

export async function awaitsUndefined(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await undefined;
  });
}

export async function awaitsResolved(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await Promise.resolve();
  });
}

export async function returnsResolved(): Promise<void> {
  await runForever((): Promise<void> => Promise.resolve());
}

async function nothing(): Promise<void> {}

export async function awaitsFunctionWithoutWait(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await nothing();
  });
}

export async function awaitsElementsOfArray(): Promise<void> {
  await runForever(async (): Promise<void> => {
    for await (const value of [1, 2]) {
      console.log(value);
    }
  });
}

const sleep = (milliseconds: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });

// The await stands in a function that the round only makes.
export async function awaitsInAnotherFunction(): Promise<void> {
  await runForever(async (): Promise<void> => {
    const pause = async (): Promise<void> => {
      await sleep(10);
    };
    console.log(pause.name);
  });
}

export async function awaitsOnOnePath(isBusy: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    if (isBusy) {
      await sleep(10);
    }
  });
}

declare function check(): void;

// An error before the await is swallowed, and the round ends.
export async function swallowsError(): Promise<void> {
  await runForever(async (): Promise<void> => {
    try {
      check();
      await sleep(10);
    } catch {
      console.log("failed");
    }
  });
}

export async function underAnotherName(): Promise<void> {
  await repeat(async (): Promise<void> => {});
}

export async function throughAnotherFile(): Promise<void> {
  await passedOn(async (): Promise<void> => {});
}

export async function throughNamespace(): Promise<void> {
  await library.runForever(async (): Promise<void> => {});
}

// Without the function the chain is undefined, and nothing waits.
export async function awaitsWhatCanBeMissing(source: { next?: () => Promise<void> }): Promise<void> {
  await runForever(async (): Promise<void> => {
    await source.next?.();
  });
}

export async function awaitsMemberOfWhatCanBeMissing(source: { next: () => Promise<void> } | undefined): Promise<void> {
  await runForever(async (): Promise<void> => {
    await source?.next();
  });
}

export async function returnsWhatItAwaited(): Promise<void> {
  await runForever(async (): Promise<void> => {
    return await Promise.resolve();
  });
}

// The type says that there can be nothing to wait for.
export async function awaitsFieldThatCanBeMissing(source: { next?: Promise<void> }): Promise<void> {
  await runForever(async (): Promise<void> => {
    await source.next;
  });
}
