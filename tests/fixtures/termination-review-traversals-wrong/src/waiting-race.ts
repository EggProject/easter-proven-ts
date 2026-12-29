import { runForever } from "@easter-proven-ts/types";
export async function f(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await Promise.race([
      new Promise<void>((r: () => void): void => {
        setTimeout(r, 1000);
      }),
      Promise.resolve(),
    ]);
  });
}
