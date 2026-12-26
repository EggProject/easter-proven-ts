// Each getter and each setter here makes the list longer that is read. Another program
// can give these lists and objects to every function, and then no function ends.

export const readOnes: number[] = [1];
export const writtenOnes: number[] = [1];
export const chosenOnes: number[] = [1];
export const collected = new Set<number>([1]);

interface Box {
  price: number;
}

interface Counter {
  count: number;
}

interface Choice {
  value: number | undefined;
}

export class GetterAdds {
  public get price(): number {
    readOnes.push(1);
    return 1;
  }
  public set price(value: number) {}
}

export class SetterAdds {
  public get count(): number {
    return 1;
  }
  public set count(value: number) {
    writtenOnes.push(value);
  }
}

export class ChoiceAdds {
  public get value(): number | undefined {
    chosenOnes.push(1);
    return 1;
  }
  public set value(value: number | undefined) {}
}

export class ElementAdds {
  public get size(): number {
    return 1;
  }
  public set size(value: number) {
    collected.add(collected.size + value);
  }
}

export function read(from: readonly number[], box: Box): number {
  let last = 0;
  for (const item of from) {
    last = box.price + item;
  }
  return last;
}

export function readWithAnIndex(from: readonly number[], box: Box): number {
  let last = 0;
  for (let index = 0; index < from.length; index++) {
    last = box.price;
  }
  return last;
}

export function readByPattern(from: readonly number[], box: Box): number {
  let last = 0;
  for (const item of from) {
    ({ price: last } = box);
    last += item;
  }
  return last;
}

export function readByPatternWithAnIndex(
  from: readonly number[],
  box: Box,
): number {
  let last = 0;
  for (let index = 0; index < from.length; index++) {
    ({ price: last } = box);
  }
  return last;
}

export function readByRestOfPattern(from: readonly number[], box: Box): void {
  let rest: Partial<Box> = {};
  for (let index = 0; index < from.length; index++) {
    ({ ...rest } = box);
  }
}

// += reads the field before it writes it.
export function readByAddition(from: readonly number[], box: Box): void {
  for (const item of from) {
    box.price += item;
  }
}

export function readByAdditionWithAnIndex(
  from: readonly number[],
  box: Box,
): void {
  for (let index = 0; index < from.length; index++) {
    box.price += 1;
  }
}

// ??= reads the field, also when it writes nothing.
export function readByChoice(from: readonly number[], choice: Choice): void {
  for (const item of from) {
    choice.value ??= item;
  }
}

export function written(from: readonly number[], counter: Counter): void {
  for (const item of from) {
    counter.count = item;
  }
}

// ++ reads the field and writes it.
export function writtenByIncrement(
  from: readonly number[],
  counter: Counter,
): void {
  for (const _item of from) {
    counter.count++;
  }
}

export function writtenByIncrementWithAnIndex(
  from: readonly number[],
  counter: Counter,
): void {
  for (let index = 0; index < from.length; index++) {
    ++counter.count;
  }
}

export function writtenByPattern(
  from: readonly number[],
  counter: Counter,
): void {
  for (const item of from) {
    ({ item: counter.count } = { item });
  }
}

export function writtenByForOf(
  from: readonly number[],
  counter: Counter,
): void {
  for (counter.count of from) {
  }
}

export function writtenByName(
  from: ReadonlySet<number>,
  element: { size: number },
  name: "size",
): void {
  for (const item of from) {
    element[name] = item;
  }
}

export function writtenInALiteral(): void {
  const own: number[] = [1];
  const box = {
    set height(value: number) {
      own.push(value);
    },
  };
  for (const item of own) {
    box.height = item;
  }
}
