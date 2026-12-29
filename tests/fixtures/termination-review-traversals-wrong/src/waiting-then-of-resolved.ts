import { runForever } from "@easter-proven-ts/types";
export async function run(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await Promise.resolve().then((): void => {});
  });
}
