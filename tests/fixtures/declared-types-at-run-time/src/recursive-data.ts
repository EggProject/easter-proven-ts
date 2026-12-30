export interface Folder {
  readonly size: number;
  readonly folders: readonly Folder[];
  readonly links?: ReadonlyMap<string, Folder>;
  readonly parent?: Folder;
}

export function sizeOf(folder: Folder): number {
  return folder.size;
}

export type Expression =
  | { readonly kind: "number"; readonly value: number }
  | { readonly kind: "sum"; readonly left: Expression; readonly right: Expression };

export function kindOf(expression: Expression): string {
  return expression.kind;
}

type First = { x: Any; k: 1 } | { x: First; y: Second };

interface Second {
  x: Any;
  y?: Second;
  n: number;
}

interface Third {
  u: Any | null;
  l: Third[];
  t?: readonly [Third, First];
}

export type Any = First | Second | Third;

export function fits(value: Any): number {
  return value === null ? 0 : 1;
}

export type Chain =
  | { readonly next: Chain | null; readonly size: number }
  | { readonly next: Chain | null; readonly size: number; readonly note?: string };

export function lastOf(chain: Chain): number {
  return chain.size;
}
