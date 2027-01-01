type Tree = { readonly name: string; readonly children: readonly Tree[] };
class Walker {
  readonly #names: string[] = [];
  visit(tree: Tree): void {
    this.#names.push(tree.name);
  }
  all(trees: readonly Tree[]): number {
    for (const tree of trees) {
      this.visit(tree);
    }
    return this.#names.length;
  }
}
export const probe = (): unknown => new Walker().all([{ name: "a", children: [] }]);
