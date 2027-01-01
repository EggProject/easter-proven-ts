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
