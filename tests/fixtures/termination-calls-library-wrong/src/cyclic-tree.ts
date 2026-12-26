class Branch {
  readonly children: Branch[] = [];
  toJSON(): object {
    return { children: this.children };
  }
}
export function f(): string {
  const branch = new Branch();
  branch.children.push(branch);
  return JSON.stringify(branch);
}
