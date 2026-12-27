interface Category {
  readonly name: string;
  readonly parent: Category | undefined;
}

export function levelOf(category: Category): number {
  return category.parent === undefined ? 0 : levelOf(category.parent) + 1;
}

export function levelOfBread(): number {
  const food: Category = { name: "food", parent: undefined };
  return levelOf({ name: "bread", parent: food });
}
