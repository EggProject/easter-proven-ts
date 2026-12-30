import { appendFileSync, copyFileSync, readFileSync, writeFileSync } from "node:fs";
export function read(name: string): string { return readFileSync(name, "utf8"); }
export function write(name: string): void { writeFileSync(name, "text"); }
export function append(name: string): void { appendFileSync(name, "text"); }
export function copy(name: string): void { copyFileSync(name, "copy"); }
