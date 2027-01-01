// The message names the place in the class of the receiver, not one in a file that comes first and has a member with the same name.
class Keeper {
  readonly all: number[][] = [];
  store(value: number[]): void {
    this.all.push(value);
  }
  set last(value: number[]) {
    this.all.push(value);
  }
}
export function byMethod(keeper: Keeper): number {
  const list = [1];
  keeper.store(list);
  return list.length;
}
export function bySetter(keeper: Keeper): number {
  const list = [1];
  keeper.last = list;
  return list.length;
}
