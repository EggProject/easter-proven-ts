interface Part {
  go(): number;
}
class Loop implements Part {
  public go(): number {
    return [1]
      .flatMap((): Part[] => [new Loop()])
      .reduce((sum: number, part: Part): number => sum + part.go(), 0);
  }
}
export function run(): number {
  return new Loop().go();
}
