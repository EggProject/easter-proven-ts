// The same two lines for an object that a loop reads.
const seen: number[] = [1];
const box: { readonly price: number } = { price: 1 };

Object.defineProperty(box, "price", { get: (): number => seen.push(1) });

export function sumOfReached(): number {
  let total = 0;
  for (const value of seen) {
    total += box.price + value;
  }
  return total;
}
