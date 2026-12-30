// Native browser data uses JavaScript values. The shared runtime uses
// cells for typed array elements so var parameters survive mutations.
// Present both views of the same array, including through a round trip.
const $pageArrays = new WeakMap(), $typedArrays = new WeakMap();

const $pageCallbacks = new WeakMap(), $typedCallbacks = new WeakMap();

function $pageCallback(fn, signature, outward, invoke) {
  if (fn == null) return fn;
  const source = outward ? $pageCallbacks : $typedCallbacks;
  const destination = outward ? $typedCallbacks : $pageCallbacks;
  let views = source.get(fn);
  if (!views) source.set(fn, views = new Map());
  if (views.has(signature)) return views.get(signature);
  // The host can keep the callback beyond the caller's final release.
  // Weak keys let the browser reclaim the wrapper and its entire closure.
  if (outward) $retain(fn);
  const view = (...args) => invoke(fn, args);
  views.set(signature, view);
  destination.set(view, new Map([[signature, fn]]));
  return view;
}

function $pageException(error) {
  if (error instanceof $ScriptError) return error;
  const message = error instanceof Error ? error.name + ", " + error.message : String(error);
  return new $ScriptError(message, 0, 0, "Exception");
}

function $pageBinding(slot, read, write) {
  return {
    get v() { return read(slot.value); },
    set v(x) { slot.value = write(x); }
  };
}

function $arrayKey(k) {
  return typeof k === "string" && /^(0|[1-9][0-9]*)$/.test(k);
}

function $outArray(a, read, write) {
  if (a == null || $pageArrays.has(a)) return $pageArrays.get(a) ?? a;
  const view = new Proxy(a, {
    get(t, k) { return $arrayKey(k) && k in t ? read(t[k].value) : t[k]; },
    set(t, k, v) {
      if (!$arrayKey(k)) t[k] = v;
      else if (k in t) t[k].value = write(v);
      else t[k] = { value: write(v) };
      return true;
    }
  });
  $pageArrays.set(a, view);
  $typedArrays.set(view, a);
  return view;
}

function $inArray(a, read, write) {
  if (a == null || $typedArrays.has(a)) return $typedArrays.get(a) ?? a;
  const view = new Proxy(a, {
    get(t, k) {
      if (!$arrayKey(k) || !(k in t)) return t[k];
      return {
        get value() { return read(t[k]); },
        set value(v) { t[k] = write(v); }
      };
    },
    set(t, k, v) {
      t[k] = $arrayKey(k) ? write(v.value) : v;
      return true;
    }
  });
  $typedArrays.set(a, view);
  $pageArrays.set(view, a);
  return view;
}

function $pageIs(value, type) {
  const d = $classes.get(type);
  if (!d?.native) return $objectIs(value, type, false);
  return value != null && value instanceof d.native();
}
