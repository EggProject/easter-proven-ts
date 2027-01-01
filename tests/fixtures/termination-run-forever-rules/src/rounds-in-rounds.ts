import { runForever } from "@easter-proven-ts/types";

const sleep = (milliseconds: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });

async function serve(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await sleep(10);
  });
}

// The first round never ends.
export async function insideAnotherRound(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await runForever(async (): Promise<void> => {
      await sleep(10);
    });
  });
}

export async function throughFunction(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await serve();
  });
}

export async function returnedInRound(): Promise<void> {
  await runForever((): Promise<void> => runForever((): Promise<void> => sleep(10)));
}
