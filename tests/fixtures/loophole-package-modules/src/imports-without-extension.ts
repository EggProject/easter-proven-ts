import { sizeOf } from "#price-tools";
export function stored(): { size: number } {
  return sizeOf("tea");
}
