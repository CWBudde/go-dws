import { onBeforeUnmount, onMounted, ref } from 'vue';
import { createDWScript } from '@cwbudde/dwscript';

export default {
    name: 'DwscriptVueExample',
    setup() {
        const code = ref("PrintLn('Vue + DWScript');");
        const output = ref('');
        const isReady = ref(false);
        const status = ref('Booting WebAssembly...');
        let instance = null;
        let unmounted = false;

        function dispose() {
            const error = instance?.dispose();
            if (error) console.error(error);
            instance = null;
        }

        onMounted(async () => {
            try {
                instance = await createDWScript();
                if (unmounted) return dispose();
                status.value = 'Ready';
                isReady.value = true;
            } catch (error) {
                status.value = `Failed to load DWScript: ${error.message}`;
            }
        });

        onBeforeUnmount(() => {
            unmounted = true;
            dispose();
        });

        const runCode = () => {
            if (!instance) {
                return;
            }
            const result = instance.eval(code.value);
            if (result instanceof Error) {
                output.value = '';
                status.value = `${result.type}: ${result.message}`;
                return;
            }

            output.value = result.output;
            status.value = result.success
                ? `Completed in ${result.executionTime} ms`
                : `${result.error.type}: ${result.error.message}`;
        };

        return { code, output, status, isReady, runCode };
    },
    template: `
        <section class="dwscript-vue-example">
            <p>{{ status }}</p>
            <textarea v-model="code" :disabled="!isReady" rows="8"></textarea>
            <button @click="runCode" :disabled="!isReady">Run DWScript</button>
            <pre>{{ output }}</pre>
        </section>
    `,
};
