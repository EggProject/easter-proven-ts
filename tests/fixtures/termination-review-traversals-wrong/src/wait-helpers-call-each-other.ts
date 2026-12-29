import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function even(count: 0 | 1 | 2 | 3 | 4): Promise<void> {
  if (count === 4) {
    await odd(3);
  } else if (count === 2) {
    await odd(1);
  }
}
async function odd(count: 0 | 1 | 2 | 3 | 4): Promise<void> {
  if (count === 3) {
    await even(2);
  } else {
    await even(0);
  }
}
export async function run(idle: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await even(4);
  });
}
