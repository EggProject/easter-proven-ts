export function h(again: boolean, run: () => number): number { if (!again) { return run(); } return h(false, (): number => h(again, run)); }
