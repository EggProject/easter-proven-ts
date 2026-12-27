// A loop puts an element into a list that the element of the read list holds.
interface Basket {
  readonly prices: string[];
}

export function addToAll(baskets: readonly Basket[], price: string): void {
  for (const basket of baskets) {
    basket.prices.push(price);
  }
}

export function addByIndex(baskets: readonly Basket[], price: string): void {
  for (let index = 0; index < baskets.length; index++) {
    baskets[index]?.prices.push(price);
  }
}

export function attach(
  baskets: readonly { readonly id: string; readonly lines: string[] }[],
  ids: string[],
): void {
  for (const id of ids) {
    const found = baskets.find(
      (basket: { readonly id: string }): boolean => basket.id === id,
    );
    found?.lines.push(id);
  }
}

// The new list that a field holds is another one than the list of the source.
export function copyTags(
  sources: readonly { readonly tags: readonly string[] }[],
): string[][] {
  const targets: string[][] = [];
  for (const source of sources) {
    const target: { readonly tags: string[] } = { tags: [] };
    for (const tag of source.tags) {
      target.tags.push(tag);
    }
    targets.push([...target.tags]);
  }
  return targets;
}

export function use(): number {
  const baskets: Basket[] = [{ prices: [] }, { prices: ["1"] }];
  addToAll(baskets, "2");
  addByIndex(baskets, "3");
  return baskets.length;
}
