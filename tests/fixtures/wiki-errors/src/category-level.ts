interface Category {
  readonly name: string;
  parent: Category | undefined;
}

export function moveUp(category: Category): void {
  category.parent = category.parent?.parent;
}

export function levelOf(category: Category): number {
  return category.parent === undefined ? 0 : levelOf(category.parent) + 1;
}
