import { runForever } from "@easter-proven-ts/types";
const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
export async function run(kind: "a" | "b"): Promise<void> {
  await runForever(async (): Promise<void> => {
    switch (kind) {
      case "a":
        await sleep(1);
        break;
      case "b":
        await sleep(2);
        break;
    }
  });
}
