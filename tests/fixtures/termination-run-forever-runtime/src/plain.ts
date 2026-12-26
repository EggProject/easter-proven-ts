// The plugin writes nothing into code because it calls runForever: expect.json compares the emitted function with this one.
import { runForever } from "@easter-proven-ts/types";

export function start(): Promise<never> {
  return runForever(async (): Promise<void> => {
    await fetch("https://shop.example/next");
  });
}
