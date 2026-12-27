// The error that is caught holds the walked list.
export function run(): void {
  const list: string[] = ["a"];
  class Held extends Error {
    public constructor(public readonly list: string[]) {
      super("a");
    }
  }
  try {
    throw new Held(list);
  } catch (problem) {
    if (problem instanceof Held) {
      for (const entry of list) {
        problem.list.push(entry);
      }
    }
  }
}
