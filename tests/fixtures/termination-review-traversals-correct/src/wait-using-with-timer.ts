import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });

export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await using lock = {
      async [Symbol.asyncDispose](): Promise<void> {
        await sleep(1);
      },
    };
  });
}
