export function adder(): (price: number) => number {
  return (price: number): number => price;
}
export function added(): number {
  return adder()(1);
}
export function chosen(isFree: boolean): (price: number) => number {
  const same = (price: number): number => price;
  return isFree ? same : (price: number): number => price;
}
