export const adder = (): ((price: number) => number) => (price: number): number => price;
export function added(): number {
  return adder()(1);
}
