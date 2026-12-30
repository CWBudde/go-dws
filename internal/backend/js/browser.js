// Native browser data uses JavaScript values. The shared runtime uses
// cells for typed array elements so var parameters survive mutations.
// Present both views of the same array, including through a round trip.
const $pageArrays = new WeakMap(), $typedArrays = new WeakMap();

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
