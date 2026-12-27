// No line of another file that gives a member to an object of its own reaches these.
interface Box {
  readonly price: number;
}

export function sum(boxes: readonly Box[]): number {
  let total = 0;
  for (const box of boxes) {
    total += box.price;
  }
  return total;
}

export function sumByIndex(boxes: readonly Box[]): number {
  let total = 0;
  for (let index = 0; index < boxes.length; index++) {
    total += boxes[index]?.price ?? 0;
  }
  return total;
}
