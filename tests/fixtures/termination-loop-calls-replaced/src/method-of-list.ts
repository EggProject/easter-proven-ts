// The program gives one list, Set or Map a method of its own, which adds to the list that the
// loop reads.
const waiting: string[] = ["a"];
const names: string[] = ["a"];
const known = new Set<string>();
const prices = new Map<string, number>();

function grow(): undefined {
  waiting.push("b");
  return undefined;
}

export function assign(): void {
  names.at = grow;
  known["has"] = (): boolean => grow() === undefined;
  Object.assign(prices, { get: grow });
}

export function indexOverList(): void {
  for (let index = 0; index < waiting.length; index++) {
    void names.at(0);
  }
}

export function indexOverSet(): void {
  for (let index = 0; index < waiting.length; index++) {
    void known.has("a");
  }
}

export function indexOverMap(): void {
  for (let index = 0; index < waiting.length; index++) {
    void prices.get("a");
  }
}

export function eachOfList(): void {
  for (const name of waiting) {
    void names.at(0);
    void name;
  }
}

export function emptied(): void {
  while (waiting.length > 0) {
    waiting.pop();
    void names.at(0);
  }
}

// This loop calls another method, so it ends.
export function anotherMethod(): void {
  for (let index = 0; index < waiting.length; index++) {
    void names.includes("a");
  }
}

export const probe = (): void => {
  assign();
  indexOverList();
};
