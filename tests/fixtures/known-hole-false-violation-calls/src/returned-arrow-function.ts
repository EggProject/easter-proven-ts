export function adder(): (price: number) => number {
  return (price: number): number => price;
}
export function added(): number {
  return adder()(1);
}
