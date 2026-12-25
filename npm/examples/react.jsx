import { useEffect, useState } from 'react';
import { createDWScript } from '@cwbudde/dwscript';

export default function DWScriptReactExample() {
    const [output, setOutput] = useState('');
    const [code, setCode] = useState("PrintLn('React + DWScript');");
    const [dws, setDws] = useState(null);
    const [loadError, setLoadError] = useState(null);

    useEffect(() => {
        let cancelled = false;
        let instance;

        function dispose() {
            const error = instance?.dispose();
            if (error) console.error(error);
        }

        createDWScript().then((engine) => {
            instance = engine;
            if (cancelled) dispose();
            else setDws(engine);
        }).catch((error) => {
            if (!cancelled) setLoadError(error);
        });

        return () => {
            cancelled = true;
            dispose();
        };
    }, []);

    const runCode = () => {
        if (!dws) return;
        const result = dws.eval(code);
        if (result instanceof Error) {
            setOutput(`${result.type}: ${result.message}`);
        } else if (!result.success) {
            setOutput(`${result.output}${result.error.type}: ${result.error.message}`);
        } else {
            setOutput(result.output);
        }
    };

    if (loadError) return <pre>Failed to load DWScript: {loadError.message}</pre>;

    return (
        <section>
            <textarea
                rows={8}
                value={code}
                onChange={(event) => setCode(event.target.value)}
                disabled={!dws}
            />
            <button onClick={runCode} disabled={!dws}>
                {dws ? 'Run DWScript' : 'Loading WASM...'}
            </button>
            <pre>{output}</pre>
        </section>
    );
}
