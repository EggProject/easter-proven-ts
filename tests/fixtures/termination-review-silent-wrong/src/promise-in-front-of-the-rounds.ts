// A Promise that every round finds in the same variable is settled from the second round on, so an await of it waits only for the microtasks.
import { runForever } from "@easter-proven-ts/types";

const sleep = (milliseconds: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });
const ofModule = sleep(1);

export async function resolvedBefore(): Promise<void> {
  const once: Promise<void> = Promise.resolve();
  await runForever((): Promise<void> => once);
}
export async function timerBefore(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await ofModule;
  });
}
export async function ofTheCaller(ready: Promise<void>): Promise<void> {
  await runForever(async (): Promise<void> => {
    await ready;
  });
}
async function waitForModule(): Promise<void> {
  await ofModule;
}
export async function behindAFunction(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await Promise.all([waitForModule(), 1]);
  });
}
export async function resolvedInTheRound(): Promise<void> {
  await runForever(async (): Promise<void> => {
    const once = Promise.resolve();
    await once;
  });
}
