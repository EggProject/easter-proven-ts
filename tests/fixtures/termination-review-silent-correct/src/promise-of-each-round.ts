// Every round waits for a timer, also where it waits for a Promise that was made in front of the rounds too.
import { runForever } from "@easter-proven-ts/types";

const sleep = (milliseconds: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });
const ofModule = sleep(1);

export async function inAConstant(): Promise<void> {
  await runForever(async (): Promise<void> => {
    const next = sleep(1);
    await next;
  });
}
export async function besideTheFirst(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await ofModule;
    await sleep(1);
  });
}
export async function replacedInEachRound(): Promise<void> {
  let next = sleep(1);
  await runForever(async (): Promise<void> => {
    await next;
    next = sleep(1);
  });
}
export async function untilTheFirstOfTwo(stop: Promise<void>): Promise<void> {
  await runForever(async (): Promise<void> => {
    await Promise.race([stop, sleep(1)]);
  });
}
