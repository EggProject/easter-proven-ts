import { runForever } from "@easter-proven-ts/types";

// What runs in each of these is not known, so neither is what it waits for.
export async function roundFromOutside(round: () => Promise<void>): Promise<void> {
  await runForever(round);
}

export async function secondName(): Promise<void> {
  const start = runForever;
  await start(async (): Promise<void> => {});
}

// The value has the type of the library and does something else.
const other: typeof import("@easter-proven-ts/types") = {
  runForever: async (): Promise<never> => {
    throw new Error("stopped");
  },
};

export async function valueWithTypeOfLibrary(): Promise<void> {
  await other.runForever(async (): Promise<void> => {});
}

declare namespace declared {
  const runForever: (round: () => Promise<void>) => Promise<never>;
}

export async function declaredValue(): Promise<void> {
  await declared.runForever(async (): Promise<void> => {});
}
