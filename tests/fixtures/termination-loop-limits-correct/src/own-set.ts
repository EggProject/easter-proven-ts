export function ownSet(box: { readonly names?: readonly string[] }): number {
  const done = new Set<string>();
  const add = (value: string): void => {
    done.add(value);
  };
  for (const value of box.names ?? []) {
    add(value);
  }
  return 1;
}
export const probe = (): unknown => ownSet({ names: ["a"] });
