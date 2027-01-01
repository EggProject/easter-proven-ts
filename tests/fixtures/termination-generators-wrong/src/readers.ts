// Each of these reads an iterable to its end, and the generator has none.
function* numbers(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}

export const inSet = (): Set<number> => new Set(numbers());
export const inArray = (): number[] => Array.from(numbers());
export const inTypedArray = (): Uint8Array => new Uint8Array(numbers());
export const inArguments = (): number => Math.max(...numbers());
export const inGroups = (): Partial<Record<string, number[]>> =>
  Object.groupBy(numbers(), (value: number): string => String(value));

export async function inAll(): Promise<number[]> {
  return await Promise.all(numbers());
}

export async function inRace(): Promise<number> {
  return await Promise.race(numbers());
}

export async function inAsynchronousArray(): Promise<number[]> {
  return await Array.fromAsync(numbers());
}

export const inIteratorArray = (): number[] => numbers().toArray();
export const inSome = (): boolean => numbers().some((value: number): boolean => value === 2);
export const inFind = (): number | undefined => numbers().find((value: number): boolean => value === 2);
export const inReduce = (): number => numbers().reduce((sum: number, value: number): number => sum + value, 0);

export function inForEach(): void {
  numbers().forEach((value: number): void => {
    console.log(value);
  });
}

// One step of these can already read the generator to its end.
export const inFilter = (): IteratorResult<number> => numbers().filter((value: number): boolean => value === 2).next();
export const inFlatMap = (): IteratorResult<number> => numbers().flatMap((): number[] => []).next();
export const inDrop = (): IteratorResult<number> => numbers().drop(Infinity).next();

export function inRest(): number {
  const [, ...others]: Iterable<number> = numbers();
  return others.length;
}

export function inParameter([first, ...others]: Iterable<number>): number {
  return first ?? others.length;
}

export function inAssignedRest(): number {
  let others: number[] = [];
  [, ...others] = numbers();
  return others.length;
}

export function inLoop(): number {
  for (const value of numbers()) {
    if (value === 2) {
      return value;
    }
  }
  return 1;
}

// The iterator is written by hand and never says that it is done.
const endless: Iterable<number> = {
  [Symbol.iterator](): Iterator<number> {
    return {
      next(): IteratorResult<number> {
        return { done: false, value: 1 };
      },
    };
  },
};
export const inOwnIterator = (): number[] => Array.from(endless);

// A Set takes the keys of a value that is no iterable by its type.
export const inUnion = (): Set<number> =>
  new Set([1]).union({ size: 1, has: (): boolean => true, keys: (): Iterator<number> => numbers() });
