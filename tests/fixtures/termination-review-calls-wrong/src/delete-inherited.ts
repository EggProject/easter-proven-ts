class Base { run(): number { return start(); } }
class Quiet extends Base { override run: () => number = (): number => 1; }
export function start(): number { const own: Quiet = new Quiet(); delete (own as { run?: () => number }).run; const kept: Base = own; return kept.run(); }
