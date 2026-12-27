// The object gets its getter in a function, and the getter adds to the walked list.
const list: string[] = ["a"];
function mark<T extends object>(target: T): T {
  return Object.defineProperty(target, "price", {
    get: (): number => list.push("b"),
  });
}
const box = mark({ price: 1 });
export function run(): number {
  let sum = 0;
  for (const entry of list) {
    sum += box.price + entry.length;
  }
  return sum;
}
