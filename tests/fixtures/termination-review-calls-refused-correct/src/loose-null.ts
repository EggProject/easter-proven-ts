class Path {
  private readonly parent: Path | null;
  private readonly name: string;
  public constructor(parent: Path | null, name: string) { this.parent = parent; this.name = name; }
  public toString(): string { return this.parent == null ? this.name : "/" + this.name; }
}
export function show(): string { return new Path(new Path(null, "a"), "b").toString(); }
