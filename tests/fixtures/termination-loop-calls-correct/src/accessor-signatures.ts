// An accessor in an interface, in the type of an object or behind abstract has no code: it says only that an object has the member. Every code that the program gives such a member here changes no list, so the loops end.
export interface Priced {
  get price(): number;
  set price(value: number);
}

export abstract class Counted {
  public abstract get count(): number;
  public abstract set count(value: number);
}

export type Named = { get label(): string; set label(value: string) };

class Row implements Priced {
  private held: number = 0;

  public get price(): number {
    return this.held;
  }

  public set price(value: number) {
    this.held = value;
  }
}

class Shelf extends Counted {
  private held: number = 0;

  public get count(): number {
    return this.held;
  }

  public set count(value: number) {
    this.held = value;
  }
}

const rows: Row[] = [new Row(), new Row()];
const shelves: Shelf[] = [new Shelf()];

export function pricedRows(): number {
  let sum: number = 0;
  for (const row of rows) {
    row.price = 2;
    sum += row.price;
  }
  return sum;
}

export function countedShelves(): number {
  let sum: number = 0;
  for (const shelf of shelves) {
    shelf.count += 1;
    sum += shelf.count;
  }
  return sum;
}

export function plainRows(plain: { price: number; count: number; label: string }[]): number {
  let sum: number = 0;
  for (const row of plain) {
    row.price = 1;
    row.count += 1;
    row.label = "sold";
    sum += row.price + row.count;
  }
  return sum;
}
