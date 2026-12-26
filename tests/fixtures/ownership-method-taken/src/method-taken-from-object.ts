import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
export function spoil(): void {
  for (const one of saved) {
    one.price = -1;
  }
}
class Shelf {
  price: number = 1;
  place(): number {
    saved.push(this);
    return 1;
  }
}
function described(): PropertyDescriptor {
  return { value: new Shelf().place };
}
export class Parcel {
  price: PositiveOrZeroNumber = 5;
  depth(): number {
    return 1;
  }
}
Object.defineProperty(Parcel.prototype, "depth", described());
export function made(parcel: Parcel): PositiveOrZeroNumber {
  const depth = parcel.depth();
  spoil();
  return parcel.price;
}
