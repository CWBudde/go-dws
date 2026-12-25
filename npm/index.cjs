const { pathToFileURL } = require('node:url');
const loaderURL = pathToFileURL(require.resolve('./loader.js'));
const startupKey = Symbol.for('@cwbudde/dwscript:' + loaderURL.href);
const loaderPromise = import('./loader.js');

function callLoader(method, ...args) {
  // Join startup before the dynamic import can yield past a failed attempt.
  const startup = globalThis[startupKey];
  if (startup?.[method]) return startup[method](...args);

  return loaderPromise.then((mod) => {
    if (typeof mod[method] !== 'function') {
      throw new Error(`Loader method not available: ${method}`);
    }
    return mod[method](...args);
  });
}

module.exports.createDWScript = (options = {}) => callLoader('createDWScript', options);
module.exports.ensureRuntimeReady = (options = {}) => callLoader('ensureRuntimeReady', options);
module.exports.getDWScriptClass = () => callLoader('getDWScriptClass');
module.exports.isRuntimeInitialized = () => callLoader('isRuntimeInitialized');
module.exports.resetRuntimeForTesting = () => callLoader('resetRuntimeForTesting');
module.exports.version = '0.1.0';

module.exports.default = module.exports.createDWScript;
