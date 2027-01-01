import { runForever } from "@easter-proven-ts/types";
const sleep = (milliseconds: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });
export async function onOnePath(isDone: boolean): Promise<void> {
  await runForever(async (): Promise<void> => {
    await (isDone ? undefined : sleep(1));
  });
}
