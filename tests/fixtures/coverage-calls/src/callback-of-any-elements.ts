export function doubledWrong(values: any[]): number[] {
  return values.map((value: number): number => value * 2);
}
export function shownWrong(prices: Map<string, any>, show: (price: number) => void): void {
  prices.forEach((price: number): void => {
    show(price);
  });
}
export function doubled(values: any[]): number[] {
  return values.map((value: unknown): number => (typeof value === "number" ? value * 2 : 0));
}
