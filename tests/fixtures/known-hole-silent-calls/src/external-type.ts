export function address(request: Request): string {
  return request instanceof Request ? "request" : "impossible";
}
