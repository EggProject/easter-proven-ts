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
class Till {
  get adder(): (price: number) => number {
    return (price: number): number => price;
  }
  adderOf(): (price: number) => number {
    return (price: number): number => price;
  }
}
export function addedByAGetter(): number {
  return new Till().adder(1);
}
export function addedByAMethod(): number {
  return new Till().adderOf()(1);
}
export async function adderLater(): Promise<(price: number) => number> {
  return (price: number): number => price;
}
export async function addedLater(): Promise<number> {
  const adder = await adderLater();
  return adder(1);
}
