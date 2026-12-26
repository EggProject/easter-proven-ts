// TypeScript reads the declarations of the library, and Node.js runs vendor/fake.js, which ends at once.
import { runForever } from "#forever";

export function start(): Promise<never> {
  return runForever(async (): Promise<void> => {
    await fetch("https://shop.example/next");
  });
}
