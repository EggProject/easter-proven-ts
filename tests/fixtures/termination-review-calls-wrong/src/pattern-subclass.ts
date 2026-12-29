class Tool { public step: () => void = (): void => { return; }; }
class Own extends Tool { public override step: () => void = (): void => { start(); }; }
let kept: Tool = new Tool();
export function keep(tool: Tool): void { kept = tool; }
export function start(): void { const { step } = kept; step(); }
export const own: Tool = new Own();
