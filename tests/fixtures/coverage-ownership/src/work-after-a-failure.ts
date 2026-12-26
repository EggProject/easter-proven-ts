import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: number;
}
async function lower(item: Item): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  item.price = -1;
}
async function fail(): Promise<void> {
  throw new Error("failed");
}
export async function caughtWrong(): Promise<PositiveOrZeroNumber> {
  const item: Item = { price: 1 };
  try {
    await Promise.all([lower(item), fail()]);
  } catch {
    item.price = 1;
  }
  await lower({ price: 1 });
  return item.price;
}
export async function finished(): Promise<PositiveOrZeroNumber> {
  const item: Item = { price: 1 };
  const other: Item = { price: 1 };
  await Promise.all([lower(other), fail()]).catch((): void => {
    void 0;
  });
  return item.price;
}
