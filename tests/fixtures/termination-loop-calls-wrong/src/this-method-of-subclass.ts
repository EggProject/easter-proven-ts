class Tool {
  items: number[] = [1];
  step(value: number): number {
    return value;
  }
  run(): number {
    let n = 0;
    for (const item of this.items) {
      void this.step(item);
    }
    return n;
  }
}
class Worse extends Tool {
  override step(value: number): number {
    return this.items.push(value);
  }
}
export const probe = (): number => new Worse().run();
