// The callback of a caller makes the node its own next in front of the loop, which counts its rounds.
interface Item {
  next: Item | undefined;
}
function count(first: Item): number {
  let found = 0;
  let current: Item | undefined = first;
  while (current !== undefined) {
    found = found + 1;
    current = current.next;
  }
  return found;
}
export function both(first: Item, give: (given: Item) => void): number {
  give(first);
  return count(first);
}

export default { both };
