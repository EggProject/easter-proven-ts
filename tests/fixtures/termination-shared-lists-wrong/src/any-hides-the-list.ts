// The type any hides that the field is the list.
interface Basket {
  prices: number[];
}
export function add(baskets: Basket[]): void {
  for (const basket of baskets) {
    basket.prices.push(1);
  }
}
export function run(): void {
  const list: any = [];
  list.push({ prices: list });
  add(list);
}
