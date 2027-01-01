import * as library from "@easter-proven-ts/types";
const { runForever: again } = library;
async function start(loop: (round: () => Promise<void>) => Promise<never>): Promise<void> {
  await loop(async (): Promise<void> => {});
}
export const run = (): Promise<void> => start(again);
