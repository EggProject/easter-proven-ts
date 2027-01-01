// The getter under the joined name adds to the walked list.
const list: string[] = ["a"];
const box = { price: 1 };
Object.defineProperty(box, "pri" + "ce", { get: (): number => list.push("b") });
export function run(): number {
  let sum = 0;
  for (const entry of list) {
    sum += box.price + entry.length;
  }
  return sum;
}
