import type { PositiveInteger } from "@easter-proven-ts/types";

declare function useReducer<State, Action>(
  reduce: (state: State, action: Action) => State,
  initial: State,
): [State, (action: Action) => void];

const add = (total: number, count: PositiveInteger): number => total + count;

export function sent(): void {
  const [, send] = useReducer<number, PositiveInteger>(add, 0);
  send(1);
}
export function sentWrong(): void {
  const [, send] = useReducer<number, PositiveInteger>(add, 0);
  send(-1);
}
