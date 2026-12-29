export function getOrEmpty(
  from: ReadonlyMap<string, readonly string[]>,
  name: string,
  done: Set<string>,
): number {
  for (const value of from.get(name) ?? []) {
    done.add(value);
  }
  return 1;
}
export const probe = (): unknown => getOrEmpty(new Map([["a", ["x"]]]), "a", new Set());
