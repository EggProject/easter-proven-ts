export function drain(values: number[]): number { if (values.length === 0) { return 0; } values.pop(); return drain(values); }
