type Step = (next: Step) => void;
const step: Step = (next: Step): void => { next(next); };
export function start(): void { setTimeout(step, 0, step); }
