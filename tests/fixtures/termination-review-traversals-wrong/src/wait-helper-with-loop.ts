import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function drain(jobs: readonly number[]): Promise<void> {
  for (const job of jobs) {
    await sleep(job);
  }
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await drain([]);
  });
}
