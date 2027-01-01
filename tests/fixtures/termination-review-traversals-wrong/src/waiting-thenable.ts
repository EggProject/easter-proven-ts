import { runForever } from "@easter-proven-ts/types";
export async function f(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await {
      then(r: () => void): void {
        r();
      },
    };
  });
}
