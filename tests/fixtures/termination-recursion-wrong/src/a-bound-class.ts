// The constructor of a class that bind gave runs what bind got.
class Runs {
  public constructor(run: () => void) {
    run();
  }
}

const Bound = Runs.bind(null, start);

export function start(): void {
  new Bound();
}
