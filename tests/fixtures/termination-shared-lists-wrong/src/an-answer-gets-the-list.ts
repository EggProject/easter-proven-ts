// The function of the caller can give the same object twice, and it gets the walked list.
interface Holder {
  list: number[];
}
export function run(take: () => Holder, walked: number[]): void {
  take().list = walked;
  for (const value of walked) {
    take().list.push(value);
  }
}
