import * as library from "@easter-proven-ts/types";
async function start(loop: (round: () => Promise<void>) => Promise<never>): Promise<void> {
  await loop(async (): Promise<void> => {});
}
export const run = (): Promise<void> => start(library["runForever"]);
