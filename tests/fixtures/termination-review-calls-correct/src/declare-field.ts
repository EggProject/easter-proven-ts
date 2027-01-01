class Base { run: () => number = (): number => 0; }
class Low extends Base { declare run: () => number; }
export function use(): number { return new Low().run(); }
