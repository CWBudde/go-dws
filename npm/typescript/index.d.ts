export type DWScriptEvent = 'output' | 'error' | 'input';

/** The first positioned error supplies one-based line and column when available. */
export interface CompileError extends Error {
    type: 'CompileError';
    source: string;
    line?: number;
    column?: number;
    /** Present for eval(). */
    executionTime?: number;
}

export interface RuntimeError extends Error {
    type: 'RuntimeError';
    /** Present for eval(). */
    source?: string;
    executionTime: number;
}

export interface ArgumentError extends Error {
    type: 'ArgumentError';
}

export interface ProgramError extends Error {
    type: 'ProgramError';
}

export interface InternalError extends Error {
    type: 'InternalError';
}

export interface InitializationError extends Error {
    type: 'InitializationError';
}

export type ScriptError = CompileError | RuntimeError;
type EvalError = ScriptError & { source: string; executionTime: number };
type CallError = ArgumentError | InternalError;
type HandleError = CallError | ProgramError;

/** Keep the original compile result. Its id is local to the instance that produced it. */
export interface Program {
    id: number;
    success: true;
}

/** After excluding direct errors with instanceof Error, narrow by success. */
export type Result<E extends ScriptError = ScriptError> = {
    /** Includes any output produced before a runtime failure. */
    output: string;
    /** Elapsed milliseconds. */
    executionTime: number;
} & ({ success: true } | { success: false; error: E });

/**
 * ReadLine() passes an empty prompt and requires a synchronous string.
 * Return '' for an empty line. A missing handler, a thrown exception or a
 * non-string result (including a Promise) causes a RuntimeError on read.
 */
type InputCallback = (prompt: string) => string;

export interface DWScriptInitOptions {
    onOutput?: (text: string) => void;
    /** Receives the same error object as compile(), run() or eval(). */
    onError?: (error: ScriptError) => void;
    /** Supplies synchronous input for ReadLine() on this instance. */
    onInput?: InputCallback;
    /** Omit or pass null to leave the current filesystem unchanged. */
    fs?: VirtualFileSystem | null;
}

export interface DWScriptInstance {
    /** Rejects with ArgumentError for invalid options or InternalError on panic. */
    init(options?: DWScriptInitOptions): Promise<null>;
    compile(source: string): Program | CompileError | CallError;
    run(program: Program): Result<RuntimeError> | HandleError;
    /** Drop one live handle on its owning instance. Returns null on success. */
    release(program: Program): null | HandleError;
    eval(source: string): Result<EvalError> | CallError;
    on(event: 'output', callback: (text: string) => void): null | CallError;
    on(event: 'error', callback: (error: ScriptError) => void): null | CallError;
    /** Replaces the synchronous ReadLine() callback, including for compiled programs. */
    on(event: 'input', callback: InputCallback): null | CallError;
    version(): { version: string; build: string; platform: string } | InternalError;
    /** Pass null or undefined to restore the built-in virtual filesystem. */
    setFileSystem(fs: VirtualFileSystem | null | undefined): null | CallError;
    /** Releases all handles and callbacks. Do not call any methods afterward. */
    dispose(): null | InternalError;
}

export interface VirtualFileSystemEntry {
    name: string;
    size?: number;
    isDir?: boolean;
    /** Modification time in milliseconds since the epoch. */
    modTime?: number;
}

/**
 * Host-supplied filesystem. Every method must return synchronously: the Go
 * side is a synchronous interface and awaiting a Promise would deadlock the
 * WASM event loop. A method returning a thenable fails with an explicit error.
 * Report failures by throwing.
 */
export interface VirtualFileSystem {
    readFile(path: string): Uint8Array | string;
    writeFile(path: string, data: Uint8Array): void;
    listDir(path: string): Array<string | VirtualFileSystemEntry>;
    delete(path: string): void;
    exists(path: string): boolean;
}

export interface RuntimeOptions {
    wasmURL?: string | URL;
    wasmBinary?: ArrayBuffer | ArrayBufferView | WebAssembly.Module;
    fetchOptions?: RequestInit;
    readyDelay?: number;
    instantiate?: (context: InstantiateContext) => Promise<WebAssembly.WebAssemblyInstantiatedSource> | WebAssembly.WebAssemblyInstantiatedSource;
}

export interface InstantiateContext {
    go: any;
    wasmBinary?: ArrayBuffer | ArrayBufferView | WebAssembly.Module;
    wasmURL?: URL;
    fetchOptions?: RequestInit;
}

export interface RuntimeHandle {
    go: any;
    instance: WebAssembly.Instance;
    runPromise?: Promise<void>;
}

export interface CreateOptions {
    runtime?: RuntimeOptions;
    autoInit?: boolean;
    initOptions?: DWScriptInitOptions;
}

export interface DWScriptConstructor {
    new (): DWScriptInstance | InitializationError;
}

/** Rejects with the startup error, InitializationError or the rejection from init(). */
export function createDWScript(options?: CreateOptions): Promise<DWScriptInstance>;
/** Rejects if runtime loading, instantiation or startup fails. */
export function ensureRuntimeReady(options?: RuntimeOptions): Promise<RuntimeHandle>;
/** Throws if the runtime has not registered the constructor. */
export function getDWScriptClass(): DWScriptConstructor;
export function isRuntimeInitialized(): boolean;
export function resetRuntimeForTesting(): void;
export const version: string;

export default createDWScript;
