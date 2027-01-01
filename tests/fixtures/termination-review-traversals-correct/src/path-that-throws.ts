import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
function stop(): never {
  throw new Error("stopped");
}
export async function run(isStopped: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    if (isStopped) {
      stop();
    } else {
      await sleep(1);
    }
  });
}
