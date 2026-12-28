export function getOrEmptyAlias(
  from: ReadonlyMap<string, readonly string[]>,
  done: string[],
): number {
  let count = 0;
  for (const value of from.get("a") ?? []) {
    done.push(value);
    count = 1;
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const one = ["x"];
    return getOrEmptyAlias(new Map([["a", one]]), one);
  })();
