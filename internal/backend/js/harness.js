// UJSCodeGenTests.Execution exposes these functions to raw asm. Typed
// DWScript Print calls continue through their regular builtin adapters.
function Print(s) {
  if (s === true) $write("True");
  else if (s === false) $write("False");
  else if (Array.isArray(s)) $write(JSON.stringify(s));
  else if (s === null) $write("Null");
  else if (s !== undefined) $write(String(s));
}
function PrintLn(s) { Print(s); $write("\n"); }

// Mutate the runtime counter even if a routine declares its own $callDepth.
function $leave() { $callDepth--; }

// Array views project the original DWScript cells. An inline aggregate
// or retained dynamic array owns its elements even when written by JS.
function $ownsElements(array) { return array[$inlineTag] || $bindings.has(array); }
const $hostArray = {
  store(array, slot, value) {
    if (!$ownsElements(array)) slot.value = value;
    else if (slot.value?.[$inlineTag]) $assign(slot.value, value);
    else $storeRef(slot, value);
  },
  resize(array, value) {
    const n = +value;
    if ($ownsElements(array) && Number.isInteger(n) && n >= 0 && n < array.length)
      $dropCells(array.splice(n));
    else array.length = n;
  },
  deleteProperty(array, key) {
    const slot = $arrayKey(key) && $ownsElements(array) && array[key];
    if (!Reflect.deleteProperty(array, key)) return false;
    if (slot) $release(slot.value);
    return true;
  }
};

// Each outward callback view owns one reference until the synchronous
// driver finishes. A destructor can throw or expose another callback.
const $hostCallbacks = [];
function $runStandalone(program) {
  try {
    program();
  } finally {
    let failed = false, failure;
    while ($hostCallbacks.length) {
      try { $release($hostCallbacks.pop()); }
      catch (error) { failed = true; failure = error; }
    }
    if (failed) throw failure;
  }
}

// Use the upstream console wrapper's message for native JS exceptions.
// Cleanup and script handlers can see the same error before it reaches
// the outer wrapper. Keep existing DWScript locations and identities.
function $hostException(error) {
  if (error instanceof $ScriptError) return error;
  const message = error?.ClassType ? error.FMessage : error?.message;
  return new $ScriptError(String(message), 0, 0, "Exception");
}
