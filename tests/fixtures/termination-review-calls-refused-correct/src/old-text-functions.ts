export function f(text: string): string { return escape(unescape(text)); }
export function g(text: string): string { return text.trimLeft().trimRight(); }
