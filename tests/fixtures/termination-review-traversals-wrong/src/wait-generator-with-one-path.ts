import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function* ticks(idle: boolean): AsyncGenerator<number, void> {
  if (idle) {
    await sleep(1);
  }
  yield 1;
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    for await (const value of ticks(idle)) {
      value;
    }
  });
}
