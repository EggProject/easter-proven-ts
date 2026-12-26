// A Set and a Map visit an entry again that was deleted and added again, so a
// deletion does not make the traversal end.
export function growingSet(): number {
  const all: Set<number> = new Set([1]);
  for (const item of all) {
    all.delete(item);
    all.add(item);
  }
  return 1;
}

export function growingMap(): number {
  const values: Map<number, number> = new Map([[1, 1]]);
  for (const [key] of values) {
    values.delete(key);
    values.set(key, 1);
  }
  return 1;
}

export function clearedSet(): number {
  const all: Set<number> = new Set([1]);
  for (const item of all) {
    all.clear();
    all.add(item);
  }
  return 1;
}

function addNext(target: Set<number>, item: number): void {
  target.add(item + 1);
}

export function growingInCalledFunction(): number {
  const all: Set<number> = new Set([1]);
  for (const item of all) {
    addNext(all, item);
  }
  return 1;
}

export function growingThroughSecondName(): number {
  const all: Set<number> = new Set([1]);
  const same: Set<number> = all.add(2);
  for (const item of all) {
    same.add(item + 1);
  }
  return 1;
}

export function growingArray(): number {
  const list: number[] = [1];
  for (const item of list) {
    list.push(item);
  }
  return 1;
}

export function growingArrayByIndex(): number {
  const list: number[] = [1];
  for (const item of list) {
    [list[list.length]] = [item];
  }
  return 1;
}

export function growingArrayByReflection(): number {
  const list: number[] = [1];
  for (const item of list) {
    Reflect.apply(list.push, list, [item]);
  }
  return 1;
}

export function growingInComparator(): number {
  const list: number[] = [1];
  for (const item of list) {
    [2, 1].sort((left: number, right: number): number => {
      list.push(item);
      return left - right;
    });
  }
  return 1;
}
