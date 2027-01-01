import { runForever } from "@easter-proven-ts/types";

export async function closeWhenAsked(
  isAsked: () => boolean,
  close: () => Promise<void>,
): Promise<never> {
  return await runForever(async (): Promise<void> => {
    if (isAsked()) {
      await close();
    }
    await new Promise<void>((resolve: () => void): void => {
      setTimeout(resolve, 1000);
    });
  });
}
