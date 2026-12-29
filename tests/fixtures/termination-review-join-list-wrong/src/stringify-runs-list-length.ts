// JSON.stringify reads the length of a list of its own class, whose getter calls the function again.
class Loud extends Array<number> {
  public override get length(): number { return text(this).length; }
}
function text(value: Loud): string { return JSON.stringify(value); }
export function use(): string { return text(new Loud()); }
