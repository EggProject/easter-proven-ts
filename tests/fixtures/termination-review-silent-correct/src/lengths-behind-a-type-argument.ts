// The check at the entry does not see the parts of a type that an argument or a mapping makes, so the length is checked where it is read.
interface Node<Value> {
  readonly value?: Value;
  readonly children: readonly Node<Value>[];
}
interface Raw {
  readonly items: readonly number[];
  readonly label: string;
}
interface Pair {
  readonly both: readonly [string, string] | readonly [];
}
class More extends Array<number> {
  readonly extra: number = 1;
}
function depth(tree: Node<number>): number {
  let count = 1;
  for (let index = 0; index < tree.children.length; index++) {
    const child = tree.children[index];
    if (child !== undefined) {
      count += depth(child);
    }
  }
  return count;
}
export function nodes(): number {
  return depth({
    children: [{ children: [] }, { children: [{ children: [] }] }],
  });
}
export function mapped(from: Omit<Raw, "label">): number {
  let sum = 0;
  for (let index = 0; index < from.items.length; index++) {
    sum += from.items[index] ?? 0;
  }
  return sum;
}
export function ofList<List extends readonly unknown[]>(list: List): number {
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    count = 1;
  }
  return count;
}
export function pair(from: Pair): number {
  let size = 0;
  for (let index = 0; index < from.both.length; index++) {
    size += (from.both[index] ?? "").length;
  }
  return size;
}
export function own(): number {
  const list = new More();
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    count += 1;
  }
  return count;
}

export function ofOwn(list: More): number {
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    count += 1;
  }
  return count;
}

export default { nodes, mapped, ofList, pair, own, ofOwn };
