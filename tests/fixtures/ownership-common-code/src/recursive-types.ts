import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Nested = Map<string, string | Nested>;
type First = Map<string, Second>;
type Second = Set<First>;
interface Tree {
  children: Tree[];
  parent?: Tree;
}
type List = (string | List)[];
type Pair = [string, Pair | undefined];
type Grow<Value> = Map<string, Grow<Value[]>>;

function text(nested: Nested): string {
  return `${nested}`;
}
export function useNested(nested: Nested): string {
  return text(nested);
}
function mutual(first: First): string {
  return `${first}`;
}
export function useMutual(first: First): string {
  return mutual(first);
}
function tree(value: Tree): string {
  return `${value}`;
}
export function useTree(value: Tree): string {
  return tree(value);
}
function list(value: List, pair: Pair): string {
  return `${value}${pair}`;
}
export function useList(value: List, pair: Pair): string {
  return list(value, pair);
}
function grow(value: Grow<string>): string {
  return `${value}`;
}
export function useGrow(value: Grow<string>): string {
  return grow(value);
}

export function control(): PositiveOrZeroNumber {
  return -1;
}
