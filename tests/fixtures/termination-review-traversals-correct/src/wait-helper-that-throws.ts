import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function fails(): Promise<void> {
  throw new Error("no");
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    if (idle) {
      await fails();
    } else {
      await sleep(1);
    }
  });
}
