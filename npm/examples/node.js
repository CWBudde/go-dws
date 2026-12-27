import createDWScript from '@cwbudde/dwscript';

async function main() {
    const dws = await createDWScript({
        initOptions: {
            onOutput: (text) => process.stdout.write(text),
        },
    });

    try {
        const program = dws.compile(`
            var i: Integer;
            for i := 1 to 3 do
                PrintLn('Hello from Node #' + IntToStr(i));
        `);
        if (program instanceof Error) throw program;

        const result = dws.run(program);
        if (result instanceof Error) throw result;
        if (!result.success) throw result.error;

        console.log('\nExecution time:', result.executionTime, 'ms');
    } finally {
        const error = dws.dispose();
        if (error) {
            console.error(error.type, error.message);
            process.exitCode = 1;
        }
    }
}

main().catch((error) => {
    console.error(error.type || 'Failed to run DWScript example', error.message);
    process.exitCode = 1;
});
