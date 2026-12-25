// Variants preserve scalar JS representations. Empty and Null are separate
// values even though they compare equal with the non-strict equality operator.
const $variantEmpty = x => x === undefined;
const $variantNull = x => x === null || x === $jsonNull;
const $variantDefined = x => x !== undefined;
const $variantString = x => typeof x === "string";
const $variantNumeric = x => typeof x === "number" || typeof x === "bigint";
const $variantArray = Array.isArray;
const $variantNot = x => !$truthy(x);

function $variantType(x) {
  if (x === $jsonNull) return 1n;
  if (x?.[$jsonLeaf] !== undefined) return typeof $scalar(x) === "string" ? 8n : 5n;
  if (x?.[$nativeInterface] !== undefined) return 0n;
  switch (typeof x) {
    case "undefined": return 0n;
    case "boolean": return 11n;
    case "number": return 5n;
    case "bigint": return 20n;
    case "string": return 256n;
    default: return x === null ? 1n : Array.isArray(x) ? 8204n : 9n;
  }
}

function $variantJSON(line, column, s) {
  try {
    return JSON.parse(s);
  } catch (e) {
    if (!(e instanceof SyntaxError)) throw e;
    throw new $ScriptError(e.message, line, column);
  }
}

// JS reorders integer-like object keys and discards duplicate names.
// Give each key token a unique non-index name before decoding so we can
// restore native insertion order (last duplicate wins at its new position).
// JSON.parse still validates all keys, values and document structure.
function $nativeJSON(line, column, s) {
  if (!s.trim()) return undefined;
  try {
    const names = new Map();
    const text = s.replace(/"(?:[^"\\]|\\.)*"([ \n\r\t]*:)?/g, (token, colon) => {
      if (!colon) return token;
      const key = "k" + names.size;
      names.set(key, JSON.parse(token.slice(0, -colon.length)).toWellFormed());
      return '"' + key + '":';
    });
    return JSON.parse(text, (_, value, context) => {
      if (value === null) return $jsonNull;
      if (typeof value === "boolean") return value;
      if (typeof value === "object") return $nativeContainer(value, names);
      // Match the native decoder's replacement of lone surrogate escapes.
      if (typeof value === "string") value = value.toWellFormed();
      if (typeof value === "number") {
        if (!Number.isFinite(value)) throw new $ScriptError("JSON number out of range", line, column);
        if (/^-?\d{1,19}$/.test(context.source)) {
          const n = BigInt(context.source);
          if ($i64(n) === n) value = n;
        }
      }
      return {[$jsonLeaf]: value};
    });
  } catch (e) {
    if (!(e instanceof SyntaxError)) throw e;
    throw new $ScriptError("JSON parse error: " + e.message, line, column);
  }
}

function $nativeContainer(value, names) {
  if (Array.isArray(value)) {
    $jsonKeys.set(value, null);
    return value;
  }
  const fields = new Map();
  for (const [k,v] of Object.entries(value)) {
    const name = names.get(k);
    fields.delete(name);
    fields.set(name, v);
  }
  const order = Array.from(fields.keys());
  // A null prototype makes "__proto__" an ordinary data key. The ownKeys
  // trap also preserves the original member order during JSON.stringify.
  const data = Object.create(null);
  for (const [k,v] of fields) data[k] = v;
  const object = new Proxy(data, {ownKeys: () => order});
  $jsonKeys.set(object, order);
  return object;
}

function $lengthMember(x, key) {
  const value = $scalar(x);
  if (typeof value === "string" || Array.isArray(value)) {
    const n = BigInt(typeof value === "string" ? Array.from(value).length : value.length);
    return x !== value || $jsonKeys.has(x) ? {[$jsonLeaf]: n} : n;
  }
  return $variantIndex(value, key);
}

// Missing JSON fields and out-of-range elements read as Unassigned. Do not
// expose inherited properties or array methods to DWScript.
function $variantIndex(x, key) {
  if (x == null || typeof x !== "object") return undefined;
  const order = $jsonKeys.get(x);
  if (order && typeof key === "bigint") {
    if (key < 0n || key >= BigInt(order.length)) return undefined;
    key = order[Number(key)];
  }
  if (Array.isArray(x) && typeof key !== "bigint") return undefined;
  return Object.hasOwn(x, key) ? x[key] : undefined;
}

function $variantText(x) {
  if (x == null) return "";
  return typeof x === "object" ? $objectText(x) : $text(x);
}

// VarToInt truncates floats and parses whole decimal strings. The explicit
// Integer cast instead rounds floats and can consume a numeric prefix.
function $variantIntDef(x, fallback) {
  if (typeof x === "number") return $trunc(x);
  if (typeof x === "boolean" || typeof x === "bigint") return BigInt(x);
  if (typeof x === "string") return $strParseInt(x) ?? fallback;
  return fallback;
}
function $variantInt(line, column, x) {
  if (x == null || x === $jsonNull) return 0n;
  const n = typeof x === "string" && x.trim() !== x ? undefined : $variantIntDef(x);
  if (n !== undefined) return n;
  throw new $ScriptError("cannot convert string '" + $variantText(x) + "' to Integer", line, column);
}
function $variantFloat(line, column, x) {
  if (x == null || x === $jsonNull) return 0;
  if ($variantNumeric(x) || typeof x === "boolean") return Number(x);
  if (typeof x === "string") {
    const n = $strParseFloat(x.replace(",", "."));
    if (n !== undefined) return n;
  }
  throw new $ScriptError("cannot convert string '" + $variantText(x) + "' to Float", line, column);
}
function $variantAsType(line, column, x, code) {
  switch (code) {
    case 0n: return undefined;
    case 2n: case 3n: case 17n: case 18n: case 19n: case 20n: return $variantInt(line, column, x);
    case 4n: case 5n: case 6n: return $variantFloat(line, column, x);
    case 8n: case 256n: case 258n: return $variantText(x);
    case 11n: return $truthy(x);
    default: throw new $ScriptError("unsupported VarType code: " + code, line, column);
  }
}
function $variantIntText(line, column, x, base = 10n) {
  return $strIntToStr(line, column, $variantInt(line, column, x), base);
}
function $variantFloatText(line, column, x, places) {
  const n = $variantFloat(line, column, x);
  return places === undefined ? $text(n) : $fixed(n, places);
}
function $variantBoolText(x) { return $text($boolean(x)); }

function $variantNeg(line, column, x) {
  if (typeof x === "bigint") return $i64(-x);
  if (typeof x === "number") return -x;
  throw new $ScriptError("expected numeric Variant", line, column);
}

function $variantBinary(op, line, column, a, b) {
  if (a == null || b == null) throw new $ScriptError("cannot perform operation on unassigned Variant", line, column);
  if (op === "add" && ($variantString(a) || $variantString(b))) return $variantText(a) + $variantText(b);
  if (typeof a === "bigint" && typeof b === "bigint") {
    switch (op) {
      case "add": return $i64(a + b);
      case "sub": return $i64(a - b);
      case "mul": return $i64(a * b);
      case "intdiv": return $i64(a / $divisor(b, line, column));
      case "mod": return a % $divisor(b, line, column);
      case "shl": return $i64(a << $shift(b, line, column));
      case "shr": return a >> $shift(b, line, column);
      case "and": return a & b;
      case "or": return a | b;
      case "xor": return a ^ b;
    }
  }
  if ($variantNumeric(a) && $variantNumeric(b)) {
    const left = Number(a), right = Number(b);
    switch (op) {
      case "add": return left + right;
      case "sub": return left - right;
      case "mul": return left * right;
      case "div": return left / right;
      case "checkeddiv": return left / $divisor(right, line, column);
      case "mod": {
        const r = left % right;
        return r === 0 ? 0 : r;
      }
    }
  }
  if (($variantNumeric(a) || typeof a === "boolean") && ($variantNumeric(b) || typeof b === "boolean")) {
    if (op === "and") return $truthy(a) && $truthy(b);
    if (op === "or") return $truthy(a) || $truthy(b);
    if (op === "xor") return $truthy(a) !== $truthy(b);
  }
  throw new $ScriptError("incompatible Variant types for " + op, line, column);
}

// Two strings compare lexically. Against a number, a string must parse
// completely and a nonnumeric string is unordered, like NaN.
function $variantComparisonNumber(x) {
  return $strParseInt(x) ?? $strParseFloat(x) ?? NaN;
}
// Native JSON containers compare by their serialized text. Keep this
// conversion local to comparisons so member access still sees the container.
function $variantComparisonValue(x) {
  if (x === $jsonNull) return null;
  return $jsonKeys.has(x) ? $objectText(x) : x;
}

function $variantCompare(op, line, column, a, b) {
  a = $variantComparisonValue(a);
  b = $variantComparisonValue(b);
  if (op === "strict") {
    if ($variantNumeric(a) && $variantNumeric(b) && typeof a !== typeof b) return Number(a) === Number(b);
    return a === b;
  }
  // Ordinary DWScript equality compares the receiver behind an interface.
  // A nil receiver compares like Null but retains its type for strict
  // equality and predicates. A display string never equals a reference.
  if ((op === "eq" || op === "ne") &&
      (a?.[$nativeInterface] !== undefined || b?.[$nativeInterface] !== undefined)) {
    if (a?.[$nativeInterface] !== undefined) a = a[$boxedView];
    if (b?.[$nativeInterface] !== undefined) b = b[$boxedView];
    const equal = a === b || (a == null && b == null);
    return op === "eq" ? equal : !equal;
  }
  if (a == null || b == null) {
    if (op !== "eq" && op !== "ne") {
      throw new $ScriptError("cannot perform operation on unassigned Variant", line, column);
    }
    const equal = a == null && b == null;
    return op === "eq" ? equal : !equal;
  }
  if ($variantString(a) && $variantNumeric(b)) a = $variantComparisonNumber(a);
  if ($variantString(b) && $variantNumeric(a)) b = $variantComparisonNumber(b);
  if (typeof a !== typeof b) {
    if ($variantNumeric(a) && $variantNumeric(b)) {
      a = Number(a);
      b = Number(b);
    } else {
      a = $variantText(a);
      b = $variantText(b);
    }
  }
  switch (op) {
    case "eq": return a === b;
    case "ne": return a !== b;
    case "lt": return a < b;
    case "le": return a <= b;
    case "gt": return a > b;
    case "ge": return a >= b;
  }
}
