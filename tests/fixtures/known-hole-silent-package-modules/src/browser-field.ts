import { sizeOf } from "text-tools";
export function stored(): { size: number } {
  return sizeOf("tea");
}
