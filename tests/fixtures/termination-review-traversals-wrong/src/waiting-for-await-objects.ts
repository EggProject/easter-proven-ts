import { runForever } from "@easter-proven-ts/types";
export async function run(): Promise<void> {
  let sum = 0;
  await runForever(async (): Promise<void> => {
    for await (const x of [{ id: 1 }]) {
      sum = x.id;
    }
  });
}
