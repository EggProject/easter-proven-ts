export function adder(): (price: number) => number {
  const same = (price: number): number => price;
  return same;
}

export function added(): number {
  return adder()(1);
}
