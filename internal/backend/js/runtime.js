
function $i64(n) {
  return BigInt.asIntN(64, n);
}

function $divisor(n, line, column) {
  if (n === 0n || n === 0) throw new $ScriptError("Division by zero", line, column);
  return n;
}

function $shift(n, line, column) {
  if (n < 0n) throw new $ScriptError("negative shift amount", line, column);
  // Larger shifts have the same low 64 bits. Never allocate an unbounded BigInt.
  return n > 64n ? 64n : n;
}

function $trunc(n) {
  if (!Number.isFinite(n) || n < -(2 ** 63) || n >= 2 ** 63) return -9223372036854775808n;
  return BigInt(Math.trunc(n));
}

function $round(n) {
  const lower = Math.floor(n);
  return $trunc(n - lower === 0.5 && lower % 2 === 0 ? lower : Math.round(n));
}

function $sqrt(n, line, column) {
  if (n < 0) throw new $ScriptError("Sqrt() of negative number (" + $fixed(n, 6n) + ")", line, column);
  return Math.sqrt(n);
}

// Ord reads one UTF-16 code unit from a Variant. Statically typed strings
// use the full code point, including a possible second surrogate.
function $variantOrdinal(x, line, column) {
  x = $variantPayload(x);
  switch (typeof x) {
    case "string": return BigInt(x.charCodeAt(0) || 0);
    case "number": return $round(x);
    case "boolean": case "bigint": return BigInt(x);
    default: throw new $ScriptError("Ord() expects enum, boolean, integer, or string", line, column);
  }
}

function $chr(n, line, column) {
  if (n < 0n || n > 0x10ffffn) throw new $ScriptError("Invalid codepoint: " + n, line, column);
  return String.fromCodePoint(Number(n));
}

function $copy(method, s, start, count) {
  if (method && start < 1n) start = 1n;
  if (start < 1n || start > s.length || count <= 0n) return "";
  const i = Number(start - 1n);
  return count === undefined ? s.slice(i) : s.slice(i, i + Number(count));
}

// Explicit casts accept a numeric prefix and map empty Variants to scalar defaults.
function $integer(x, line, column) {
  x = $scalar(x);
  if (x === $variantNil) throw new $ScriptError("cannot cast NIL to Integer", line, column);
  if (x === $jsonNull) throw new $ScriptError("Not a value", line, column);
  if (typeof x === "number") return $round(x);
  if (x !== null && typeof x === "object") throw new $ScriptError("cannot cast OBJECT to Integer", line, column);
  if (typeof x !== "string") return BigInt(x ?? 0);
  // Discard leading zeros and bound the conversion before constructing a BigInt.
  const match = /^\s*([+-]?)0*(\d+)/.exec(x);
  if (match && match[2].length <= 19) {
    const n = BigInt(match[1] + match[2]);
    if ($i64(n) === n) return n;
  }
  throw new $ScriptError("cannot convert string '" + x + "' to Integer", line, column);
}

// Hexadecimal floats require a binary exponent. Keep 16 significant
// hex digits and one sticky bit so even long inputs use a bounded BigInt.
function $hexFloat(whole, fraction, exponent) {
  const digits = (whole + fraction).replace(/^0+/, "");
  if (!digits) return 0;
  const head = digits.slice(0, 16);
  let bits = BigInt("0x" + head);
  if (/[^0]/.test(digits.slice(head.length))) bits |= 1n;
  const power = exponent + 4 * (digits.length - head.length - fraction.length);
  if (power >= -1074) return Number(bits) * 2 ** power;
  // Subnormal: round once to the nearest multiple of 2^-1074.
  if (power < -1138) return 0;
  const unit = 1n << BigInt(-1074 - power);
  const quotient = bits / unit;
  const remainder = bits % unit;
  const up = remainder * 2n > unit || (remainder * 2n === unit && quotient % 2n !== 0n);
  return Number(quotient + BigInt(up)) * Number.MIN_VALUE;
}

// fmt.Sscanf also accepts a decimal mantissa followed by lowercase p
// and a signed integer. Split extreme powers so the scale itself fits.
function $binaryScale(n, exponent) {
  if (exponent.includes("_")) return undefined;
  const parts = /^([+-]?)0*(\d+)/.exec(exponent);
  if (parts[2].length > 19) return undefined;
  const power = BigInt(parts[1] + parts[2]);
  if ($i64(power) !== power) return undefined;
  if (n === 0) return n;
  // Beyond this range even the smallest or largest finite operand saturates.
  let e = Math.max(-2100, Math.min(2100, Number(power)));
  while (e > 1023) { n *= 2 ** 1023; e -= 1023; }
  while (e < -1022) { n *= 2 ** -960; e += 960; }
  return n * 2 ** e;
}

// Scan first, then validate. A malformed exponent or separator belongs to
// the token and must fail even when the preceding digits would parse.
function $numeric(s, prefix) {
  const hex = /^[+-]?0x/i.test(s);
  const match = hex
    ? /^([+-]?)0x([\da-f_]*)(?:\.([\da-f_]*))?(?:([pP])([+-]?[\d_]*))?/i.exec(s)
    : /^([+-]?)([\d_]*)(?:\.([\d_]*))?(?:([eEpP])([+-]?[\d_]*))?/.exec(s);
  const [token, sign, whole, fraction = "", marker, exponent] = match;
  if (!prefix && token.length !== s.length) return undefined;
  if (!whole && !fraction || hex && !marker) return undefined;
  if ((!hex && whole.startsWith("_")) || /__|_$/.test(whole) || /^_|__|_$/.test(fraction)) return undefined;
  if (marker && (!/^[+-]?\d/.test(exponent) || /__|_$/.test(exponent))) return undefined;

  let n;
  if (hex) {
    n = $hexFloat(whole.replace(/_/g, ""), fraction.replace(/_/g, ""), Number(exponent.replace(/_/g, "")));
    if (sign === "-") n = -n;
  } else if (marker === "p" || marker === "P") {
    if (!prefix || marker !== "p") return undefined;
    n = Number(token.slice(0, token.indexOf("p")).replace(/_/g, ""));
    return Number.isFinite(n) ? $binaryScale(n, exponent) : undefined;
  } else {
    n = Number(token.replace(/_/g, ""));
  }
  return Number.isFinite(n) ? n : undefined;
}

function $float(x, line, column) {
  x = $scalar(x);
  if (x === $variantNil) throw new $ScriptError("cannot cast NIL to Float", line, column);
  if (x === $jsonNull) throw new $ScriptError("Not a value", line, column);
  if (x !== null && typeof x === "object") throw new $ScriptError("cannot cast OBJECT to Float", line, column);
  if (typeof x !== "string") return Number(x ?? 0);
  const s = x.trimStart();
  if (/^nan/i.test(s)) return NaN;
  if (/^[+-]?inf/i.test(s)) return s[0] === "-" ? -Infinity : Infinity;
  const n = $numeric(s, true);
  if (n !== undefined) return n;
  throw new $ScriptError("cannot convert string '" + x + "' to Float", line, column);
}

function $truthy(x) {
  x = $scalar(x);
  if (x === $jsonNull || x === $variantNil || x?.[$nativeInterface] === false) return false;
  return typeof x === "number" ? x !== 0 : !!x;
}

function $boolean(x) {
  x = $scalar(x);
  if (typeof x !== "string") return $truthy(x);
  const s = x.trim();
  if (/^(t|y|yes|true|nan|[+-]?inf(?:inity)?)$/i.test(s)) return true;
  return !!$numeric(s, false);
}

// JS rounds decimal ties away from zero. For ties-to-even, decrement an
// odd final digit only at an exact midpoint. Scaling a binary float by
// 2^places is exact and the remaining factor 5^places is odd.
function $halfEven(x, places, digits) {
  const last = Number(digits.slice(-1));
  if (last % 2 === 0) return digits;
  x = Math.abs(x);
  if (places >= 0) {
    if ((x * 2 ** places) % 1 !== 0.5) return digits;
  } else {
    const scale = 10n ** BigInt(-places);
    if (!Number.isInteger(x) || BigInt(x) % scale !== scale / 2n) return digits;
  }
  return digits.slice(0, -1) + (last - 1);
}

function $text(x) {
  x = $scalar(x);
  if (x === $variantNil) return "nil";
  if (x === $jsonNull || $jsonKeys.has(x) || x?.[$nativeInterface] !== undefined) return $objectText(x);
  if (typeof x === "boolean") return x ? "True" : "False";
  if (typeof x !== "number") return String(x ?? "");
  if (Number.isNaN(x)) return "NAN";
  if (!Number.isFinite(x)) return x < 0 ? "-INF" : "INF";
  if (Object.is(x, -0)) return "-0";
  // DWScript uses 15 significant digits and exponents outside [-4, 14].
  const [digits, exponent] = x.toExponential(14).split("e");
  const e = Number(exponent);
  const mantissa = $halfEven(x, 14 - e, digits);
  if (e < -4 || e >= 15) return Number(mantissa) + "E" + e;
  return String(Number(mantissa + "e" + e));
}

function $fixed(x, places) {
  if (places > 15n) return $text(x);
  if (places < 0n) {
    const scale = 10 ** -Number(places);
    x = Math.sign(x) * Math.round(Math.abs(x) / scale) * scale;
    places = 0n;
  }
  if (Number.isNaN(x)) return "NaN";
  if (!Number.isFinite(x)) return x < 0 ? "-Inf" : "+Inf";
  const n = Number(places);
  const sign = x < 0 || Object.is(x, -0) ? "-" : "";
  x = Math.abs(x);
  if (x >= 1e21) return sign + BigInt(x) + (n ? "." + "0".repeat(n) : "");
  return sign + $halfEven(x, n, x.toFixed(n));
}

// A native JSON null prints as JSON. Ordinary Variant Null has its own
// spelling. No string property in a parsed object can forge these markers.
const $jsonNull = Object.freeze({});
// Preserve the connector's VarType for numeric and string leaves until
// an operation requests their scalar value. No public fields are exposed.
const $jsonLeaf = Symbol("JSON scalar");
const $jsonKeys = new WeakMap();
function $isJSONValue(x) {
  return x === $jsonNull || x?.[$jsonLeaf] !== undefined || $jsonKeys.has(x);
}
// A fresh slot and a missing connector member use undefined. Explicit
// Unassigned and nil have distinct comparison and predicate behavior.
const $explicitUnassigned = Symbol("Unassigned");
const $variantNil = Symbol("nil");
const $operationResult = Symbol("Variant operator result");
function $variantBox(x) { return x?.[$operationResult] ?? x; }
// A numeric library argument or collection key can still be a JSON
// connector. Strip only the markers introduced by Variant evaluation.
function $variantPayload(x) {
  return x === $explicitUnassigned ? undefined : $variantBox(x);
}
function $scalar(x) {
  return x?.[$jsonLeaf] ?? $variantPayload(x);
}
const $boxedView = Symbol("interface");
const $nativeInterface = Symbol("native interface");
function $objectText(x) {
  if (x[$nativeInterface] !== undefined) return x[$nativeInterface] ? "TInterfaceSymbol" : "nil";
  const native = $jsonKeys.has(x);
  const text = JSON.stringify(x, (_, value) => {
    if (value === $jsonNull) return null;
    value = $scalar(value);
    if (native && typeof value === "number") {
      // DWScript writes integral doubles in the signed 64-bit range
      // exactly. Other finite numbers use 15 significant digits.
      if (Number.isInteger(value) && value >= -(2 ** 63) && value < 2 ** 63) {
        return JSON.rawJSON(String(BigInt(value)));
      }
      return JSON.rawJSON($text(value));
    }
    return typeof value === "bigint" ? JSON.rawJSON(String(value)) : value;
  });
  if (!native) return text;
  // Match complete JSON escape sequences before escaping individual
  // UTF-16 units. This keeps a literal backslash followed by u000a intact.
  return text.replace(/\\(?:u[0-9a-f]{4}|.)|[/\u0100-\uffff]/g, part => {
    if (part.length === 2) return part;
    if (part.length === 6) return "\\u" + part.slice(2).toUpperCase();
    if (part === "/") return "\\/";
    return "\\u" + part.charCodeAt(0).toString(16).toUpperCase().padStart(4, "0");
  });
}

// Records and static arrays have inline storage. Clone only inline children,
// preserving references (including recursive dynamic arrays) at every depth.
const $inlineTag = Symbol("inline");
const $storage = Symbol("instance");
const $setTag = Symbol("set");
function $inline(cells) {
  cells[$inlineTag] = true;
  return cells;
}

function $clone(v) {
  return v?.[$inlineTag] ? $inline(v.map($cloneCell)) : v;
}

function $cloneCell(cell) {
  return { value: $clone(cell.value) };
}

// Preserve addresses already passed to var parameters across assignment.
function $assign(dest, src) {
  for (let i = 0; i < src.length; i++) {
    const v = src[i].value;
    if (v?.[$inlineTag]) $assign(dest[i].value, v);
    else $storeRef(dest[i], v);
  }
}

function $offset(index, low, length, line, column) {
  const offset = index - low;
  if ($checked && (offset < 0n || offset >= length)) {
    const bound = offset < 0n ? "Lower" : "Upper";
    throw new $ScriptError(bound + " bound exceeded! Index " + index, line, column);
  }
  return Number(offset);
}

// An element address denotes an index, even if a var parameter is live
// across a resize or reorder. Resolve the current cell on every access.
function $writable(addr) {
  return addr.writable ? addr.writable() : addr.value;
}

function $slot(base, indirect, offset, index) {
  function cell(write) {
    const cells = indirect ? (write ? $writable(base) : base.value) : base;
    const current = cells[offset];
    if (current) return current;
    if ($checked) throw new $ScriptError("Upper bound exceeded! Index " + index);
    // Unchecked JS reads return undefined. Extend only on a write.
    if (write) cells[offset] = {value: undefined};
    return cells[offset];
  }
  return {
    managed: true,
    get value() { return cell()?.value; },
    set value(v) {
      const slot = cell(true);
      if (index === undefined || indirect || base[$inlineTag] || $bindings.has(base)) $storeRef(slot, v);
      else slot.value = v;
    },
    writable() { return cell(true).value; }
  };
}

function $index(base, indirect, index, low, line, column) {
  const a = indirect ? base.value : base;
  const i = $offset(index, low, a?.length ?? 0, line, column);
  return $slot(base, indirect, i, index);
}

function $stringIndex(s, index, line, column) {
  return s[$offset(index, 1n, s.length, line, column)];
}

function $stringSet(s, index, char, line, column) {
  const i = $offset(index, 1n, s.length, line, column);
  if (!char.length) throw new $ScriptError("cannot assign empty string to string index", line, column);
  return s.slice(0, i) + char[0] + s.slice(i + 1);
}

function $truncate(a, length) {
  if ($bindings.has(a)) $dropCells(a.splice(length));
  else a.length = length;
}

function $resize(a, n, init, line, column) {
  if (n < 0n) throw new $ScriptError("Array.SetLength expects non-negative length, got " + n, line, column);
  if (n > 0xffffffffn) throw new $ScriptError("Array length too large", line, column);
  const old = a.length;
  if (n < old) $truncate(a, Number(n));
  else if (n > old) {
    a.length = Number(n);
    for (let i = old; i < a.length; i++) {
      a[i] = { value: init() };
      if ($bindings.has(a)) $retain(a[i].value);
    }
  }
  return a;
}

function $arrayAdd(a, groups) {
  const start = a.length;
  for (const cells of groups) {
    // Capture length before appending, in case the source is the receiver.
    const n = cells?.length ?? 0;
    for (let i = 0; i < n; i++) {
      const cell = $cloneCell(cells[i]);
      a.push(cell);
      if ($bindings.has(a)) $retain(cell.value);
    }
  }
  return BigInt(start);
}

// Array.Insert validates the bounds first, then converts a boxed Float
// before growing or shifting any slots. Both decimal separators are valid.
function $arrayFloat(value) {
  if (typeof value !== "string") return Number(value ?? 0);
  const text = value.trim().replace(",", ".");
  if (/^[0-9eE+.-]+$/.test(text) && Number.isFinite(Number(text))) return Number(text);
  throw new $ScriptError(JSON.stringify(value) + " is not a valid floating point value", 0, 0, "Exception");
}

function $arrayInsert(a, index, value, convertFloat, line, column) {
  const i = $offset(index, 0n, a.length + 1, line, column);
  if (convertFloat) value = $arrayFloat(value);
  a.splice(i, 0, { value: $clone(value) });
  if ($bindings.has(a)) $retain(value);
}

function $arrayDelete(a, index, count, line, column) {
  if (index < 0n || index >= a.length) {
    throw new $ScriptError("Array.Delete index " + index + " out of bounds (0.." + (a.length - 1) + ")", line, column);
  }
  if (count < 0n) throw new $ScriptError("Array.Delete count must be non-negative, got " + count, line, column);
  const removed = a.splice(Number(index), Number(count));
  if ($bindings.has(a)) $dropCells(removed);
}

function $arrayCopy(a, start, count, line, column) {
  a ??= [];
  const i = start === undefined ? 0 : $offset(start, 0n, a.length, line, column);
  if (count < 0n) throw new $ScriptError("Positive count expected (got " + count + ")", line, column);
  return a.slice(i, count === undefined ? undefined : i + Number(count)).map($cloneCell);
}

function $elementEqual(x, y) {
  x = $variantPayload(x);
  y = $variantPayload(y);
  if ($isJSONValue(x) || $isJSONValue(y)) return $variantCompare("eq", 0, 0, x, y);
  // JS collections compare references by identity, including bound
  // functions. Two separately bound methods are distinct array entries.
  if (x?.[$setTag]) return !!y?.[$setTag] && $setEqual(x, y);
  if (!x?.[$inlineTag]) return x === y;
  return x.every((cell, i) => $elementEqual(cell.value, y[i].value));
}

// Variant arrays use ordinary equality. Map keys retain their distinct
// hash and identity rules, including nil versus an empty slot.
function $arrayIndexOf(a, value, low, variant, start = low) {
  for (let i = Math.max(0, Number(start - low)); i < (a?.length ?? 0); i++) {
    const item = a[i].value;
    const match = variant && $nativeVariants
      ? $variantCompare("eq", 0, 0, item, value)
      : $elementEqual(item, value);
    if (match) return low + BigInt(i);
  }
  return -1n;
}

function $arrayMath(a, transform) {
  for (const cell of a) cell.value = transform(cell.value);
  return a;
}

function $arrayPeek(a, line, column) {
  if ($checked && !a?.length) {
    const error = new $ScriptError("Upper bound exceeded! Index 0", line, column);
    error.routine = $frames[$callDepth].routine;
    throw error;
  }
  return $clone(a.at(-1)?.value);
}

function $message(error) {
  if (error.className || !error.line) return error.message;
  const context = error.routine ? " in " + error.routine : "";
  return error.message + context + " [line: " + error.line + ", column: " + error.column + "]";
}

// Print uses JavaScript's shortest round-tripping decimal representation.
// Explicit conversions still use the DWScript spellings implemented by $text.
// The WebAssembly host replaces this binding to print native spellings.
let $printNumber = String;
function $printText(x) {
  x = $scalar(x);
  if (x === null) return "Null";
  if (typeof x === "object") return x[$storage] ? String(x) : $objectText(x);
  if (typeof x === "number") return $printNumber(x);
  return $text(x);
}

function $arrayMove(a, from, to, line, column) {
  const i = $offset(from, 0n, a.length, line, column);
  const j = $offset(to, 0n, a.length, line, column);
  if (i !== j) a.splice(j, 0, a.splice(i, 1)[0]);
}

function $arraySwap(a, first, second, line, column) {
  const i = $offset(first, 0n, a.length, line, column);
  const j = $offset(second, 0n, a.length, line, column);
  [a[i], a[j]] = [a[j], a[i]];
  return a;
}

function $arraySort(a) {
  return a.sort((x, y) => x.value < y.value ? -1 : x.value > y.value ? 1 : 0);
}

function $arrayPack(a) {
  let n = 0;
  for (const cell of a) {
    if (cell.value !== "") a[n++] = cell;
  }
  a.length = n;
  return a;
}

function $arrayConcat(groups) {
  const result = [];
  $arrayAdd(result, groups);
  return result;
}

function $arrayRemove(a, target, variant, start) {
  const index = $arrayIndexOf(a, target, 0n, variant, start);
  if (index >= 0n) {
    const removed = a.splice(Number(index), 1);
    if ($bindings.has(a)) $dropCells(removed);
  }
  return index;
}

function $arrayPop(a, line, column) {
  if ($checked && !a?.length) throw new $ScriptError("Upper bound exceeded! Index 0", line, column);
  return a.pop()?.value;
}

function $raised(error, line, column) {
  return error ?? new $ScriptError("Object not instantiated", line, column);
}

function $exceptionIs(error, name) {
  if (error == null) return false;
  if (name === "exception" || error.className?.toLowerCase() === name) return true;
  // Script classes may descend from a built-in exception in another unit.
  for (let t = error.exceptionClass?.[$classRef]; t; t = $classes.get(t).parent) {
    if ($classes.get(t).name.toLowerCase() === name) return true;
  }
  return false;
}

function $newException(ref, message, line, column) {
  const error = new $ScriptError(message, line, column, $classes.get($classID(ref, line, column)).name);
  error.exceptionClass = ref;
  return error;
}

// Match the interpreter's default recursion limit without catching unrelated
// JavaScript RangeErrors or counting calls to runtime helpers.
let $callDepth = 0;
const $maxDepth = 1024;
const $frames = [{routine: "", line: 0, column: 0}];
function $enter(routine) {
  if ($callDepth >= $maxDepth) {
    throw new $ScriptError("Maximal recursion exceeded (" + $maxDepth + ")", 0, 0, "EScriptStackOverflow");
  }
  $callDepth++;
  const frame = $frames[$callDepth] ??= {};
  frame.routine = routine;
  frame.line = frame.column = 0;
}

function $position(line, column) {
  const frame = $frames[$callDepth];
  frame.line = line;
  frame.column = column;
}

// Snapshot DWScript locations before unwinding. Native helper calls have no
// frame and a synthetic exception omits its unpositioned innermost frame.
function $trace(line, column) {
  const trace = [];
  for (let i = $callDepth; i >= 0; i--) {
    const frame = $frames[i];
    if (i !== $callDepth) {
      line = frame.line;
      column = frame.column;
    }
    if (line > 0) trace.push(frame.routine + " [line: " + line + ", column: " + column + "]");
  }
  return trace.join("\n");
}
