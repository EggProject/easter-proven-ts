import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function* one(): AsyncGenerator<number, void> {
  yield 1;
}
async function* twice(): AsyncGenerator<number, void> {
  yield* one();
  yield* [2];
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    for await (const value of twice()) {
      value;
    }
  });
}
