import { runForever } from "@easter-proven-ts/types";

const sleep = (milliseconds: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });

export async function awaitsTimer(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await sleep(10);
  });
}

export async function returnsTimer(): Promise<void> {
  await runForever((): Promise<void> => sleep(10));
}

// The error leaves runForever and arrives at the caller.
export async function throwsBeforeAwait(): Promise<void> {
  await runForever(async (): Promise<void> => {
    throw new Error("stopped");
  });
}

export async function throwsOrAwaits(isStopped: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    if (isStopped) {
      throw new Error("stopped");
    }
    await sleep(10);
  });
}

export async function awaitsOnEveryPath(isBusy: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    if (isBusy) {
      await sleep(10);
    } else {
      await sleep(1000);
    }
  });
}

declare function check(): void;

export async function awaitsAfterError(): Promise<void> {
  await runForever(async (): Promise<void> => {
    try {
      check();
    } catch {
      console.log("failed");
    }
    await sleep(10);
  });
}

export async function sideBySide(): Promise<void> {
  await Promise.all([
    runForever(async (): Promise<void> => {
      await sleep(10);
    }),
    runForever(async (): Promise<void> => {
      await sleep(20);
    }),
  ]);
}

// Where the chain stops, the default waits.
export async function awaitsDefaultOfWhatCanBeMissing(source: { next?: () => Promise<void> }): Promise<void> {
  await runForever(async (): Promise<void> => {
    await (source.next?.() ?? sleep(10));
  });
}

export async function awaitsWhatIsThere(source: { next?: () => Promise<void> }): Promise<void> {
  await runForever(async (): Promise<void> => {
    const wait = source.next?.();
    if (wait === undefined) {
      await sleep(10);
    } else {
      await wait;
    }
  });
}
