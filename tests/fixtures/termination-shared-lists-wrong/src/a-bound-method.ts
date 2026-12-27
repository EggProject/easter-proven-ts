// A call of what bind gives names neither the Map nor the list that bind got.
export function byMethod(names: string[]): void {
  const groups = new Map<string, string[]>();
  const put = groups.set.bind(groups);
  put("a", names);
  for (const name of names) {
    groups.get("a")?.push(name);
  }
}

export function byArguments(names: string[]): void {
  const groups = new Map<string, string[]>();
  const put = groups.set.bind(groups, "a", names);
  put();
  for (const name of names) {
    groups.get("a")?.push(name);
  }
}

class Keeps {
  public constructor(public readonly list: string[]) {}
}

export function byConstructor(names: string[]): void {
  const make = Keeps.bind(null, names);
  const kept = new make();
  for (const name of names) {
    kept.list.push(name);
  }
}
