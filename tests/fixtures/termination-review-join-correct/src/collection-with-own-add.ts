const seen: string[] = [];
class Names extends Set<string> {
  public override add(name: string): this { seen.push(name); return super.add(name.trim()); }
}
class Prices extends Map<string, number> {
  public override set(name: string, price: number): this { return super.set(name.trim(), price); }
}
class Runner extends Set<() => void> { public override add(run: () => void): this { run(); return super.add(run); } }
export function sizes(): number { return new Names([" a", "a "]).size + new Prices([[" a", 1]]).size + new Runner([(): void => { seen.push("b"); }]).size; }
