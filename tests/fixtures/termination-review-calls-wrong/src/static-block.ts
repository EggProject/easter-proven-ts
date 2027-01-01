class Base { static run(): number { return start(); } }
export function start(): number { class Own extends Base { static readonly kept: number = super.run(); } return Own.kept; }
