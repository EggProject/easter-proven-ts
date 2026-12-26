import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface Shop {
  items: Record<string, Item>;
  newest: Item;
}
function open(item: Item): Shop {
  return { items: { tea: item }, newest: item };
}
function lower(item: { price: number }): void {
  item.price = -1;
}
function look(item: Item): number {
  return item.price;
}
export function itemsWrong(): Record<string, Item> {
  const shop = open({ price: 1 });
  lower(shop.newest);
  return shop.items;
}
export function itemsRead(): Record<string, Item> {
  const shop = open({ price: 1 });
  look(shop.newest);
  return shop.items;
}
