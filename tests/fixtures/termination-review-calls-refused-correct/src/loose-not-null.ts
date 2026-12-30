class Path {
  private readonly parent: Path | undefined;
  public constructor(parent: Path | undefined) { this.parent = parent; }
  public valueOf(): number { return this.parent != undefined ? 1 : 2; }
}
export function show(): number { return Number(new Path(new Path(undefined))); }
