class Box {
  *three(): Generator<number> {
    yield 1;
  }
}
class Endless extends Box {
  override *three(): Generator<number> {
    while (true) {
      yield 1;
    }
  }
}
function own(box: Box): number[] {
  return [...box.three()];
}
own(new Endless());

export {};
