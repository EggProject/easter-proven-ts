export function make(): number {
  class Inner {
    static size: number = 0;
    static {
      Inner.size = make();
    }
  }
  return Inner.size;
}
