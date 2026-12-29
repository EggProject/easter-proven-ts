import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
function maybe(idle: boolean): Promise<void> {
  if (idle) {
    return sleep(1);
  }
  return Promise.resolve();
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await maybe(idle);
  });
}
