const seen: string[] = [];
class Names extends Set<string> {
  public override add(name: string): this { seen.push(name); super.add(name.trim()); return this; }
}
class Prices extends Map<string, number> {
  public override set(name: string, price: number): this { super.set(name.trim(), price); return this; }
}
class Runner extends Set<() => void> { public override add(run: () => void): this { run(); super.add(run); return this; } }
export function sizes(): number { return new Names([" a", "a "]).size + new Prices([[" a", 1]]).size + new Runner([(): void => { seen.push("b"); }]).size; }
