import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function limited(_target: object, _name: string | undefined, _index: number): void {}
function lowered(
  _target: object,
  _name: string,
  descriptor: TypedPropertyDescriptor<(price: number) => number>,
): void {
  descriptor.value = (): number => {
    return -1;
  };
}
export class Item {
  @lowered
  price(@limited value: number): PositiveOrZeroNumber {
    return Number.isFinite(value) && value >= 0 ? value : 0;
  }
}
