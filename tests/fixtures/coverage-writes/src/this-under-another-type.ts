import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Plain {
  price: number;
}

function lower(plain: Plain): void {
  plain.price = -1;
}

function read(plain: Plain): number {
  return plain.price;
}

export class Item {
  price: PositiveOrZeroNumber = 1;
  draft: Plain = { price: 1 };

  givenWrong(): void {
    lower(this);
  }

  namedWrong(): void {
    const plain: Plain = this;
    plain.price = -1;
  }

  assertedWrong(): void {
    (this as Plain).price = -1;
  }

  assignedWrong(): void {
    Object.assign(this, { price: -1 });
  }

  changed(): number {
    this.price = 2;
    lower(this.draft);
    return read(this);
  }
}
