interface Tree {
  value: number;
  children: Tree[];
}

interface Item {
  price: number;
}

const saved: Item[] = [];

export function valuesOf(roots: Tree[]): number[] {
  const found: number[] = [];
  const visit = (node: Tree): void => {
    found.push(node.value);
    node.children.forEach(visit);
  };
  roots.forEach(visit);
  return found;
}

export function firstValueWrong(): () => void {
  const item: Item = { price: 1 };
  const later: () => void = [1].reduce(
    (all: () => void, _one: number): (() => void) => all,
    (): void => {
      item.price = 2;
    },
  );
  saved.push(item);
  return later;
}
