// The program gives its object away, gets it back, and writes the walked list into it.
interface Holder {
  list: number[];
}
const holder: Holder = { list: [] };
export function open(give: (held: Holder) => void): void {
  give(holder);
}
export function run(take: () => Holder, walked: number[]): void {
  take().list = walked;
  for (const value of walked) {
    holder.list.push(value);
  }
}
