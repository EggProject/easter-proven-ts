// An assertion gives the name of a method the type number.
interface Basket { readonly prices: number[] }
export function run(baskets: Basket[], other: Basket): void {
  const key = "push" as unknown as number;
  for (const basket of baskets) {
    const add = baskets[key] as unknown as (one: Basket) => number;
    add.call(baskets, basket);
    void other;
  }
}
