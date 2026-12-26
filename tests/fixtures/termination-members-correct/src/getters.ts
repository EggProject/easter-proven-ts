// A getter that makes no list longer can stand behind a field that a traversal reads: the
// plugin searches its code.
export class Person {
  readonly #first: string;

  public constructor(first: string) {
    this.#first = first;
  }

  // An order has a field of this name; its getter makes no list longer.
  public get name(): string {
    return this.#first;
  }
}

interface Order {
  readonly name: string;
}

export function lastName(orders: readonly Order[]): string {
  let text = "";
  for (const order of orders) {
    text = order.name;
  }
  return text;
}

export class Report {
  // The list is a new one in every call.
  public get title(): string {
    const parts: string[] = [];
    parts.push("a");
    return parts.join("");
  }
}

export function lastTitle(reports: ReadonlySet<{ readonly title: string }>): string {
  let text = "";
  for (const { title } of reports) {
    text = title;
  }
  return text;
}

export class Price {
  #kept = 0;

  public get amount(): number {
    return this.#kept;
  }

  public set amount(value: number) {
    this.#kept = value;
  }
}

export function raised(prices: readonly { amount: number }[]): void {
  for (const price of prices) {
    price.amount += 1;
  }
}
