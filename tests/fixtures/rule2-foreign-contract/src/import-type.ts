// The type import("...") names the helper without an import statement.
type Hidden = import("../../../../packages/types/internal").Contract<number, "value > 0">;

export function useHidden(value: Hidden): Hidden {
  return value;
}
