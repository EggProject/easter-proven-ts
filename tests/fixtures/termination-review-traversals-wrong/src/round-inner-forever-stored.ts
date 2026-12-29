import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
export async function run(): Promise<void> {
  await runForever(async (): Promise<void> => {
    const both = Promise.all([
      runForever(async (): Promise<void> => {
        await sleep(1);
      }),
    ]);
    await both;
    console.log("SECOND PART REACHED");
  });
}
