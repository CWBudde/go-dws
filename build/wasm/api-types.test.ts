// Compile with tsc --strict --noEmit --target es2022 --module esnext --moduleResolution bundler.
import type { DWScriptInstance } from '../../npm/typescript/index';

declare const instance: DWScriptInstance;
const program = instance.compile('PrintLn(42);');
if (program instanceof Error) throw program;

const released = instance.release(program);
if (released !== null) {
    const kind: 'ArgumentError' | 'ProgramError' = released.type;
    const message: string = released.message;
    console.error(kind, message);
}
// @ts-expect-error The numeric ID alone cannot identify the original handle.
instance.release(program.id);
// @ts-expect-error A handle is required.
instance.release();
