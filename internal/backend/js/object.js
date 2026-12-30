// The same object backs class, interface and Variant views. Symbols keep
// storage and runtime metadata out of Variant field lookup and iteration.
const $classes = new Map();
const $classRef = Symbol("class");

// Each class has one canonical reference shared across static class-of
// types. Keep descriptors private when a class reference is boxed.
class $ClassRef {
  constructor(type) { this[$classRef] = type; }
  toString() { return $classes.get(this[$classRef]).name; }
  toJSON() { return this.toString(); }
}

function $classID(ref, line, column) {
  if (!ref) throw new $ScriptError("ClassType is nil", line, column);
  return ref[$classRef];
}

function $classOf(x, routine, line, column) {
  return $classes.get($objectState(x, false, routine, line, column).type).ref;
}

function $classParent(ref, line, column) {
  const parent = $classes.get($classID(ref, line, column)).parent;
  return $classes.get(parent)?.ref ?? null;
}

function $classCast(ref, target, label, line, column) {
  if (ref == null) return null;
  if (ref[$classRef] && $objectIs(ref, target)) return ref;
  const source = $classes.get(ref[$classRef])?.name ?? "Variant";
  throw new $ScriptError('Cannot cast "' + source + '" to class "' + label + '"', line, column);
}

class $Object {
  constructor(type) {
    const fields = [];
    const chain = [];
    for (let d = $classes.get(type); d; d = $classes.get(d.parent)) chain.push(d);
    for (const d of chain.reverse()) {
      for (const cell of d.fields()) {
        // Freshly initialized arrays and maps already belong to this
        // instance before their first mutation through a field.
        $retain(cell.value);
        fields.push(cell);
      }
    }
    this[$storage] = {type, fields, refs: 0, destroying: false, destroyed: false};
  }
  toString() { return $classes.get(this[$storage].type).name + " instance"; }
}

function $objectState(x, fromInterface, routine, line, column) {
  const state = x?.[$storage];
  if ($checked && (!state || state.destroyed)) {
    const message = state ? "Object already destroyed" : fromInterface ? "Interface is nil" : "Object not instantiated";
    const error = new $ScriptError(message, line, column);
    error.routine = routine;
    throw error;
  }
  return state;
}

function $checkReceiver(x, allowNil, routine, line, column) {
  if (x != null || !allowNil) $objectState(x, false, routine, line, column);
}

function $objectClassName(x, fromInterface, routine, line, column) {
  const type = x?.[$classRef] ?? $objectState(x, fromInterface, routine, line, column).type;
  return $classes.get(type).name;
}

function $objectIs(x, target, direct = false) {
  for (let t = x?.[$storage]?.type ?? x?.[$classRef]; t; t = $classes.get(t).parent) {
    const interfaces = $classes.get(t).interfaces;
    if (direct ? interfaces.get(target) : t === target || interfaces.has(target)) return true;
  }
  return false;
}

// A boxed interface serializes as its public bindings, never the object's
// data. Cache one view per instance to retain Variant comparison identity.
class $InterfaceView {
  constructor(x) { this[$boxedView] = x; }
  toJSON() { return []; }
}

function $boxInterface(x) {
  if (x == null) return null;
  return x[$storage].view ??= new $InterfaceView(x);
}

// In the native ABI an interface boxed in a Variant keeps its type even
// when the receiver is nil. Keep the receiver for casts and ownership.
const $nilInterface = new $InterfaceView(null);
function $boxNativeInterface(x) {
  const view = x == null ? $nilInterface : $boxInterface(x);
  view[$nativeInterface] = x != null;
  return view;
}

function $objectCast(x, target, label, fromInterface, toInterface, line, column) {
  if (x == null || x === $nilInterface) return null;
  x = x[$boxedView] ?? x;
  if (x[$storage] && $objectIs(x, target)) return x;
  const source = $classes.get(x[$storage]?.type)?.name ?? "Variant";
  let message;
  if (fromInterface) {
    const kind = toInterface ? "interface" : "class";
    message = 'Cannot cast interface of "' + source + '" to ' + kind + ' "' + label + '"';
  } else if (toInterface) {
    message = 'Class "' + source + '" does not implement interface "' + label + '"';
  } else {
    message = 'Cannot cast instance of type "' + source + '" to class "' + label + '"';
  }
  // Class casts raise ordinary exceptions. Interface conversion faults
  // include the source position in their caught message.
  throw new $ScriptError(message, line, column, toInterface ? undefined : "Exception");
}

// Search the most derived class first. The method key consists of a
// declaration number and a slot, so overloads and unrelated interfaces
// can use the same name and slot without colliding.
function $method(x, key, fromInterface, classMethod, routine, line, column) {
  const type = classMethod ? $classID(x, line, column) : $objectState(x, fromInterface, routine, line, column).type;
  for (let d = $classes.get(type); d; d = $classes.get(d.parent)) {
    const method = d.methods.get(key);
    if (method) return method;
  }
  throw new $ScriptError("Trying to call an abstract method", line, column);
}

function $objectFree(x, line, column) {
  if (!x) return;
  const state = $objectState(x, false, "", line, column);
  if (state.destroying) return;
  state.destroying = true;
  try {
    for (let d = $classes.get(state.type); d; d = $classes.get(d.parent)) {
      if (d.destroy) return d.destroy(x);
    }
  } finally {
    state.destroyed = true;
    $dropCells(state.fields);
  }
}

// Captures bind the leading parameters of a verified routine. Snapshot
// inline values, leaving boxes shared when nested routines mutate a local.
const $bound = Symbol("bound");
function $bind(fn, captures) {
  const values = captures.map($clone);
  const closure = fn.bind(undefined, ...values);
  closure[$bound] = {fn, values};
  return closure;
}

function $callable(fn, line, column) {
  if (!fn) throw new $ScriptError("Function pointer is nil", line, column);
  return fn;
}

function $sortBy(array, compare, line, column) {
  const fn = $callable(compare, line, column);
  return array.sort((a, b) => Number(fn($clone(a.value), $clone(b.value))));
}

function $sameFunction(left, right) {
  if (left === right) return true;
  const a = left?.[$bound], b = right?.[$bound];
  // Two references to the same method of the same receiver compare
  // equal, even though binding produced distinct JavaScript functions.
  return !!a && !!b && a.fn === b.fn && a.values.length === 1 && b.values.length === 1
    && (a.values[0] instanceof $Object || a.values[0] instanceof $ClassRef) && a.values[0] === b.values[0];
}

// Reference-valued locals have explicit retain/release in IR. Aggregate
// slots own their values independently, including while aliased by a var
// parameter. Inline children are part of the owning storage.
const $bindings = new WeakMap();

function $retain(x) {
  if (x == null || typeof x !== "object" && !x[$bound]) return;
  if (x[$inlineTag]) {
    for (const cell of x) $retain(cell.value);
    return;
  }
  const state = (x[$boxedView] ?? x)[$storage];
  if (state) state.refs++;
  else if (x[$bound] || x instanceof $Assoc || Array.isArray(x) && !x[$setTag]) {
    const n = $bindings.get(x) ?? 0;
    $bindings.set(x, n + 1);
    if (!n && x[$bound]) {
      for (const value of x[$bound].values) $retain(value);
    } else if (!n && Array.isArray(x)) {
      for (const cell of x) $retain(cell?.value);
    }
  }
}

function $release(x) {
  if (x == null || typeof x !== "object" && !x[$bound]) return;
  if (x[$inlineTag]) return $dropCells(x);
  const object = x[$boxedView] ?? x;
  const state = object[$storage];
  if (state) {
    if (!state.destroyed && state.refs && --state.refs === 0) $objectFree(object);
    return;
  }
  const n = $bindings.get(x);
  if (!n) return;
  if (n > 1) $bindings.set(x, n - 1);
  else {
    $bindings.delete(x);
    if (x[$bound]) {
      for (const value of x[$bound].values) $release(value);
    } else if (x instanceof $Assoc) x.clear(true);
    else $dropCells(x);
  }
}

function $dropCells(cells) {
  for (const cell of cells) $release(cell?.value);
}

function $storeRef(addr, next) {
  if (addr.managed) {
    addr.value = next;
    return;
  }
  const prev = addr.value;
  if (prev === next) return;
  $retain(next);
  try {
    $release(prev);
    addr.value = next;
  } catch (error) {
    $release(next);
    throw error;
  }
}
