export function optional(box: { readonly names?: readonly string[] }, done: Set<string>): number {
  for (const value of box.names ?? []) {
    done.add(value);
  }
  return 1;
}
export const probe = (): unknown => optional({ names: ["a"] }, new Set());
