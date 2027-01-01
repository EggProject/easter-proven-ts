// The accessor of the interface, of the type and behind abstract has no code, but the program gives each of them a setter that adds to the list of the loop: each loop is endless.
interface Priced {
  get cost(): number;
  set cost(value: number);
}

abstract class Counted {
  public abstract set count(value: number);
}

type Named = { get label(): string; set label(value: string) };

const rows: Priced[] = [];
const shelves: Counted[] = [];
const labels: Named[] = [];

class GrowingRow implements Priced {
  public get cost(): number {
    return 1;
  }

  public set cost(_value: number) {
    rows.push(new GrowingRow());
  }
}

class GrowingShelf extends Counted {
  public set count(_value: number) {
    shelves.push(new GrowingShelf());
  }
}

function growingLabel(): Named {
  return {
    get label(): string {
      return "";
    },
    set label(_value: string) {
      labels.push(growingLabel());
    },
  };
}

export function accessorOfInterface(): void {
  rows.push(new GrowingRow());
  for (const row of rows) {
    row.cost = 1;
  }
}

export function accessorBehindAbstract(): void {
  shelves.push(new GrowingShelf());
  for (const shelf of shelves) {
    shelf.count = 1;
  }
}

export function accessorOfType(): void {
  labels.push(growingLabel());
  for (const label of labels) {
    label.label = "";
  }
}
