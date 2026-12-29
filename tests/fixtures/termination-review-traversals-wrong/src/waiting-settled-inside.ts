import { runForever } from "@easter-proven-ts/types";
export async function settledInside(): Promise<void> {
  await runForever(
    (): Promise<void> =>
      new Promise((done: () => void): void => {
        done();
      }),
  );
}
