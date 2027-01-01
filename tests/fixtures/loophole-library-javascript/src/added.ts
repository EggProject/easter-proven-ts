// TypeScript adds the declaration to those of the library, and no JavaScript belongs to it.
import { runForever } from "@easter-proven-ts/types";

declare module "@easter-proven-ts/types" {
  export function runTwice(round: () => Promise<void>): Promise<never>;
}

export function start(): Promise<never> {
  return runForever(async (): Promise<void> => {
    await fetch("https://shop.example/next");
  });
}
