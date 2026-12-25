import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Point {
  left: number;
  top: number;
}
export type Listener<Value> = (value: Value) => void;
type Moved = Extract<{ kind: "moved"; at: Readonly<Point> } | { kind: "ended" }, { kind: "moved" }>;
export function tell(
  point: Readonly<Point>,
  part: Readonly<Pick<Point, "left">>,
  moved: Readonly<Moved>,
  listeners: readonly Listener<Readonly<Point> | Readonly<Pick<Point, "left">> | Readonly<Moved>>[],
): number {
  for (const listener of listeners) {
    listener(point);
    listener(part);
    listener(moved);
  }
  return point.left + part.left + moved.at.top;
}
