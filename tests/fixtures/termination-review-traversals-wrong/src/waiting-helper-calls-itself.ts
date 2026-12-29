import { runForever, type PositiveOrZeroInteger } from "@easter-proven-ts/types";
async function down(count: PositiveOrZeroInteger): Promise<void> {
  if (count > 0) {
    await down(count - 1);
  }
}
export async function run(): Promise<void> {
  await runForever(async (): Promise<void> => {
    await down(3);
  });
}
