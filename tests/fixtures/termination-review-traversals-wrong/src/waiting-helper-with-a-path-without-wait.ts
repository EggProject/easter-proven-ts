import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function maybe(idle: boolean): Promise<void> {
  if (idle) {
    await sleep(10);
  }
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await maybe(idle);
  });
}
