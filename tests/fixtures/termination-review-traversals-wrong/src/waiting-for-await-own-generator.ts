import { runForever } from "@easter-proven-ts/types";
async function* one(): AsyncGenerator<number, void> {
  yield 1;
}
export async function run(): Promise<void> {
  let sum = 0;
  await runForever(async (): Promise<void> => {
    for await (const x of one()) {
      sum = x;
    }
  });
}
