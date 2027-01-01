// What a function from outside gives is checked against a plain type too. A function of the type () => void may give anything.
export function raised(read: () => number): number {
  return read() + 1;
}

export function size(read: () => string): number {
  return read().length;
}

export async function raisedLater(read: () => Promise<number>): Promise<number> {
  return (await read()) + 1;
}

export function ran(run: () => void): boolean {
  const given = run();
  return given === undefined;
}

export function tagged(read: (texts: TemplateStringsArray) => number): number {
  const given = read`tea`;
  return [given].length;
}

export async function raisedLaterOrNow(read: () => Promise<number> | number): Promise<number> {
  return (await read()) + 1;
}

export async function raisedLike(read: () => PromiseLike<number>): Promise<number> {
  return (await read()) + 1;
}

interface Counter {
  count(): number;
}

export function counted(counter: Counter | undefined): number {
  return counter?.count() ?? 0;
}
