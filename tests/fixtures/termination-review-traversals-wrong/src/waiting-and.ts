import { runForever } from "@easter-proven-ts/types";
export async function run(ready: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await (ready && Promise.resolve());
  });
}
