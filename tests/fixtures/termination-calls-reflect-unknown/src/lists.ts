// Lists for Reflect.apply that are not written in the call: reading them can run code.
function kept(price: number): number {
  return price;
}
const getter = {
  length: 1,
  get 0(): number {
    return throughGetter();
  },
};
const size = {
  get length(): number {
    return throughLength();
  },
};
export function throughGetter(): number {
  const read: number = Reflect.apply(kept, undefined, getter);
  return read;
}
export function throughLength(): number {
  const read: number = Reflect.apply(kept, undefined, size);
  return read;
}
export function givenList(list: readonly number[]): number {
  const read: number = Reflect.apply(kept, undefined, list);
  return read;
}
