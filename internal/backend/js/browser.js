// Cache array views and callback wrappers by identity and static type.
// The same native value can have multiple DWScript signatures. Each view
// must use its own conversions and map back to the original page value.
const $pageViews = new WeakMap(), $typedViews = new WeakMap();

function $pageView(value, signature, outward, create) {
  if (value == null) return value;
  const source = outward ? $pageViews : $typedViews;
  const destination = outward ? $typedViews : $pageViews;
  let views = source.get(value);
  if (!views) source.set(value, views = new Map());
  if (views.has(signature)) return views.get(signature);
  const view = create();
  views.set(signature, view);
  destination.set(view, new Map([[signature, value]]));
  return view;
}

function $pageCallback(fn, signature, outward, invoke, retained) {
  return $pageView(fn, signature, outward, () => {
    // The host can keep the callback beyond the caller's final release.
    // Weak keys let the browser reclaim the wrapper and its entire closure.
    if (outward) {
      $retain(fn);
      retained?.push(fn);
    }
    return (...args) => invoke(fn, args);
  });
}

function $pageException(error) {
  if (error instanceof $ScriptError) return error;
  const message = error instanceof Error ? error.name + ", " + error.message : String(error);
  return new $ScriptError(message, 0, 0, "Exception");
}

// Variant numeric casts use DWScript's round-to-even conversion. Keep
// integral strings and native bigints out of the lossy Number path.
function $pageInteger(value) {
  return typeof value === "number" ? $round(value) : BigInt(value);
}

function $pageBinding(slot, read, write, store) {
  return {
    get v() { return read(slot.value); },
    set v(x) {
      const next = write(x);
      if (store) store(slot, next);
      else slot.value = next;
    }
  };
}

function $arrayKey(k) {
  return typeof k === "string" && /^(0|[1-9][0-9]*)$/.test(k);
}

function $outArray(a, signature, read, write, owner) {
  return $pageView(a, signature, true, () => new Proxy(a, {
    get(t, k) { return $arrayKey(k) && k in t ? read(t[k].value) : t[k]; },
    set(t, k, v) {
      if (k === "length" && owner) owner.resize(t, v);
      else if (!$arrayKey(k)) t[k] = v;
      else {
        const next = write(v);
        const slot = t[k] ??= {};
        if (owner) owner.store(t, slot, next);
        else slot.value = next;
      }
      return true;
    },
    deleteProperty: owner?.deleteProperty
  }));
}

function $inArray(a, signature, read, write) {
  return $pageView(a, signature, false, () => new Proxy(a, {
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
  }));
}

function $pageIs(value, type) {
  const d = $classes.get(type);
  if (!d?.native) return $objectIs(value, type, false);
  return value != null && value instanceof d.native();
}
