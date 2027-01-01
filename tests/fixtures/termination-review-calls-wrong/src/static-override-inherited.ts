class First extends Promise<void> { public static override resolve(): any { void run(); return Promise.reject(new Error("a")); } }
class Second extends First {}
export async function run(): Promise<void> { void Second.all([1]); }
