import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function growingArray(): PositiveOrZeroNumber {
  const list: number[] = [1];
  for (const item of list) {
    list.push(item);
  }
  return 1;
}

export function growingIndex(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    values.push(1);
  }
  return 1;
}

export function growingInBody(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; ; index++) {
    if (index >= values.length) {
      return 1;
    }
    values.push(1);
  }
}

export function growingFlag(): PositiveOrZeroNumber {
  const values: number[] = [1];
  let more = true;
  for (let index = 0; more; index++) {
    values.push(1);
    more = index < values.length;
  }
  return 1;
}

export function queueRefilled(): PositiveOrZeroNumber {
  const queue: number[] = [1];
  while (queue.length > 0) {
    const item = queue.pop() ?? 0;
    queue.push(item);
  }
  return 1;
}

interface Entry {
  next: Entry | undefined;
}

export function cyclicList(): PositiveOrZeroNumber {
  const first: Entry = { next: undefined };
  first.next = first;
  let current: Entry | undefined = first;
  while (current !== undefined) {
    current = current.next;
  }
  return 1;
}

class Link {
  get next(): Link | undefined {
    return new Link();
  }
}

export function getterChain(): PositiveOrZeroNumber {
  let link: Link | undefined = new Link();
  while (link !== undefined) {
    link = link.next;
  }
  return 1;
}

export function pushOfNothing(): PositiveOrZeroNumber {
  const values: number[] = [];
  while (values.length < 10) {
    values.push();
  }
  return 1;
}

export function pushOfEmptySpread(none: readonly number[]): PositiveOrZeroNumber {
  const values: number[] = [];
  while (values.length < 10) {
    values.push(...none);
  }
  return 1;
}

export function popOfEmpty(): PositiveOrZeroNumber {
  const values: number[] = [1];
  while (values.length >= 0) {
    values.pop();
  }
  return 1;
}

function size(values: readonly number[]): PositiveOrZeroInteger {
  return values.length;
}

export function growingBehindCall(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < size(values); index++) {
    values.push(1);
  }
  return 1;
}

class Box {
  readonly values: number[] = [1];

  get size(): PositiveOrZeroInteger {
    return this.values.length;
  }

  add(): void {
    this.values.push(1);
  }
}

export function growingBehindGetter(): PositiveOrZeroNumber {
  const box = new Box();
  for (let index = 0; index < box.size; index++) {
    box.add();
  }
  return 1;
}

export function growingByElement(): PositiveOrZeroNumber {
  const values: number[] = [1];
  for (let index = 0; index < values.length; index++) {
    values[values.length] = 1;
  }
  return 1;
}

export function growingByAlias(): PositiveOrZeroNumber {
  const values: number[] = [1];
  const same = values;
  for (let index = 0; index < values.length; index++) {
    same.push(1);
  }
  return 1;
}

export function growingByReplacement(): PositiveOrZeroNumber {
  let values: readonly number[] = [1];
  for (let index = 0; index < values.length; index++) {
    values = [...values, 1];
  }
  return 1;
}

export function takesOnlySometimes(flag: boolean): PositiveOrZeroNumber {
  const queue: number[] = [1];
  while (queue.length > 0) {
    if (flag) {
      queue.pop();
    }
  }
  return 1;
}

export function handsWorkBack(): PositiveOrZeroNumber {
  const left: number[] = [1];
  const right: number[] = [];
  while (left.length > 0 || right.length > 0) {
    if (left.length > 0) {
      left.pop();
      right.push(1);
    } else {
      right.pop();
      left.push(1);
    }
  }
  return 1;
}
