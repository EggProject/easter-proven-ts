import { runForever } from "@easter-proven-ts/types";
import * as library from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
type Loop = (round: () => Promise<void>) => Promise<never>;
async function start(loop: Loop): Promise<void> {
  await loop(async (): Promise<void> => {});
}

export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await Promise.race([
      runForever(async (): Promise<void> => {
        await sleep(1);
      }),
      runForever(async (): Promise<void> => {
        await sleep(2);
      }),
    ]);
    console.log("SECOND");
  });
}
