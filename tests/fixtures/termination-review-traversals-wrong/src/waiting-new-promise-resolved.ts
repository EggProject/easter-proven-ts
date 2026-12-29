import { runForever } from "@easter-proven-ts/types";
export async function run(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await new Promise<void>((resolve: () => void): void => {
      resolve();
    });
  });
}
