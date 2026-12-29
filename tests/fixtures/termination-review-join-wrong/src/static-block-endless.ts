export class Limits {
  static lowest: number = 0;
  static {
    while (Limits.lowest < 1) {
      Limits.lowest -= 1;
    }
  }
}
