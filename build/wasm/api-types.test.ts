// Compile with tsc --strict --noEmit --target es2022 --module esnext --moduleResolution bundler.
import createDWScript, { getDWScriptClass } from '../../npm/typescript/index';
import type {
    ArgumentError, CompileError, DWScriptInstance, InitializationError, InternalError,
    ProgramError, Result, RuntimeError,
} from '../../npm/typescript/index';

declare function expectType<T>(value: T): void;

const DWScript = getDWScriptClass();
const raw = new DWScript();
if (raw instanceof Error) {
    expectType<InitializationError>(raw);
    expectType<'InitializationError'>(raw.type);
} else {
    expectType<DWScriptInstance>(raw);
}

const instance = await createDWScript();
const initialized = instance.init({
    fs: null,
    onInput(prompt) {
        expectType<string>(prompt);
        return '';
    },
    onError(error) {
        expectType<CompileError | RuntimeError>(error);
        if (error.type === 'CompileError') {
            expectType<string>(error.source);
            expectType<number | undefined>(error.line);
            expectType<number | undefined>(error.column);
        } else {
            expectType<'RuntimeError'>(error.type);
        }
    },
});
expectType<Promise<null>>(initialized);
await initialized;

type CallError = ArgumentError | InternalError;
type HandleError = CallError | ProgramError;
expectType<null | CallError>(instance.on('error', (error) => {
    expectType<CompileError | RuntimeError>(error);
}));
expectType<null | CallError>(instance.on('output', (text) => expectType<string>(text)));
expectType<null | CallError>(instance.on('input', (prompt) => {
    expectType<string>(prompt);
    return 'line';
}));
// @ts-expect-error ReadLine requires a synchronous string from onInput.
instance.init({ onInput: async () => 'line' });
// @ts-expect-error A Promise cannot supply input to a synchronous read.
instance.on('input', () => Promise.resolve('line'));
// @ts-expect-error Use the empty string for an empty line.
instance.init({ onInput: () => null });
// @ts-expect-error Input is never coerced to a string.
instance.on('input', () => 42);
expectType<null | CallError>(instance.setFileSystem(undefined));
expectType<null | CallError>(instance.setFileSystem(null));

// @ts-expect-error Reset requires explicit null or undefined.
instance.setFileSystem();

const program = instance.compile('PrintLn(42);');
// @ts-expect-error Compilation might have returned a direct error.
instance.run(program);
if (program instanceof Error) {
    expectType<CompileError | CallError>(program);
    if (program.type === 'CompileError') expectType<string>(program.source);
    throw program;
}
expectType<true>(program.success);

const run = instance.run(program);
if (run instanceof Error) {
    expectType<HandleError>(run);
    expectType<'ProgramError' | 'ArgumentError' | 'InternalError'>(run.type);
} else if (!run.success) {
    expectType<RuntimeError>(run.error);
    expectType<number>(run.error.executionTime);
} else {
    expectType<string>(run.output);
    // @ts-expect-error Successful results have no error.
    run.error.message;
}

const evaluated = instance.eval('bad');
// @ts-expect-error Check for a direct error before accessing result fields.
evaluated.output;
if (evaluated instanceof Error) {
    expectType<CallError>(evaluated);
    expectType<'ArgumentError' | 'InternalError'>(evaluated.type);
} else {
    expectType<Result>(evaluated);
    expectType<number>(evaluated.executionTime);
    if (!evaluated.success) {
        expectType<string>(evaluated.error.source);
        expectType<number>(evaluated.error.executionTime);
        if (evaluated.error.type === 'CompileError') {
            expectType<number | undefined>(evaluated.error.line);
        } else {
            expectType<RuntimeError>(evaluated.error);
        }
    }
}

expectType<null | HandleError>(instance.release(program));
// @ts-expect-error The numeric ID alone cannot identify the original handle.
instance.release(program.id);
// @ts-expect-error A handle is required.
instance.release();
// @ts-expect-error Source must be a string.
instance.eval(42);
// @ts-expect-error The handler must also accept compilation failures.
instance.on('error', (_: RuntimeError) => {});

const info = instance.version();
if (info instanceof Error) {
    expectType<'InternalError'>(info.type);
} else {
    expectType<string>(info.version);
}
expectType<null | InternalError>(instance.dispose());
