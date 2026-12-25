// The JS target uses UTF-16 code units and 1-based string positions.
// Numeric slice boundaries saturate at the ends of the string.
function $strUpper(s) { return s.toUpperCase(); }
function $strLower(s) { return s.toLowerCase(); }
function $strTrim(s, left, right) {
  return left === undefined ? s.trim() : $strDeleteRight($strDeleteLeft(s, left), right);
}
function $strTrimLeft(s, n) { return n === undefined ? s.trimStart() : $strDeleteLeft(s, n); }
function $strTrimRight(s, n) { return n === undefined ? s.trimEnd() : $strDeleteRight(s, n); }
function $strSlice(s, start, count) { return $copy(false, s, start, count); }
function $strSubstring(s, start, end) {
  if (start < 1n) start = 1n;
  return $copy(false, s, start, end - start);
}
function $strLeft(s, n) { return n <= 0n ? "" : s.slice(0, Number(n)); }
function $strRight(s, n) { return n <= 0n ? "" : s.slice(-Number(n)); }
function $strCharAt(s, n) { return s.charAt(Number(n) - 1); }
function $strDeleteLeft(s, n) { return n <= 0n ? s : s.slice(Number(n)); }
function $strDeleteRight(s, n) { return n <= 0n ? s : s.slice(0, -Number(n)); }
function $strDelete(s, at, n) {
  if (at < 1n || n <= 0n) return s;
  const i = Number(at) - 1;
  return s.slice(0, i) + s.slice(i + Number(n));
}
function $strInsert(source, target, at) {
  const i = Math.max(0, Number(at) - 1);
  return target.slice(0, i) + source + target.slice(i);
}
// Expansion lengths can exceed the JS engine's string limit. Make native
// range errors catchable by script handlers at the call's source position.
function $strBounded(fn) {
  return (line, column, ...args) => {
    try {
      return fn(...args);
    } catch (e) {
      if (!(e instanceof RangeError)) throw e;
      throw new $ScriptError("Invalid string length", line, column);
    }
  };
}
const $strSetLength = $strBounded((s, n) => $strLeft(s, n).padEnd(Number(n)));
const $strPadLeft = $strBounded((s, n, pad = "") => s.padStart(Number(n), pad[0] || " "));
const $strPadRight = $strBounded((s, n, pad = "") => s.padEnd(Number(n), pad[0] || " "));
const $strRepeat = $strBounded((s, n) => n <= 0n || !s ? "" : s.repeat(Number(n)));
function $strRepeatChar(line, column, s, n) { return $strRepeat(line, column, s[0] || " ", n); }
function $strReverse(s) { return s.split("").reverse().join(""); }
function $strQuote(s, quote = "") {
  const q = quote[0] || "'";
  return q + s.split(q).join(q + q) + q;
}
const $strReplace = $strBounded((s, old, replacement, n = -1n) => {
  if (!old || n < -1n || n === 0n) return s;
  // A callback preserves literal replacement text, including "$&" and "$1".
  return s.replaceAll(old, () => {
    if (n === 0n) return old;
    if (n > 0n) n--;
    return replacement;
  });
});
function $strReplaceMacros(s, cells, open = "", close = "") {
  if (!cells) return s;
  const suffix = open ? close || open : "";
  for (let i = 0; i + 1 < cells.length; i += 2) {
    s = $strReplace(0, 0, s, open + cells[i].value + suffix, cells[i + 1].value);
  }
  return s;
}

function $strBeginsWith(s, prefix) { return prefix !== "" && s.startsWith(prefix); }
function $strEndsWith(s, suffix) { return suffix !== "" && s.endsWith(suffix); }
function $strContains(s, t) { return s.includes(t); }
function $strFind(s, needle, start = 1n) {
  if (!needle || start < 1n) return 0n;
  return BigInt(s.indexOf(needle, Number(start) - 1) + 1);
}
function $strPos(needle, s, start) {
  if (!needle && s && start === undefined) return 1n;
  return $strFind(s, needle, start);
}
function $strRevPos(needle, s) { return needle ? BigInt(s.lastIndexOf(needle) + 1) : 0n; }
function $strBefore(s, delimiter, last = false) {
  const i = last ? s.lastIndexOf(delimiter) : s.indexOf(delimiter);
  return !delimiter || i < 0 ? s : s.slice(0, i);
}
function $strBeforeLast(s, delimiter) { return $strBefore(s, delimiter, true); }
function $strAfter(s, delimiter, last = false) {
  const i = last ? s.lastIndexOf(delimiter) : s.indexOf(delimiter);
  return !delimiter || i < 0 ? "" : s.slice(i + delimiter.length);
}
function $strAfterLast(s, delimiter) { return $strAfter(s, delimiter, true); }
function $strBetween(s, left, right) { return $strBefore($strAfter(s, left), right); }
function $strIsDelimiter(delims, s, at) {
  return at > 0n && at <= s.length && delims.includes(s[Number(at) - 1]);
}
function $strLastDelimiter(delims, s) {
  for (let i = s.length - 1; i >= 0; i--) {
    if (delims.includes(s[i])) return BigInt(i + 1);
  }
  return 0n;
}
function $strFindDelimiter(delims, s, start = 1n) {
  if (start < 1n) return -1n;
  for (let i = Number(start) - 1; i < s.length; i++) {
    if (delims.includes(s[i])) return BigInt(i + 1);
  }
  return -1n;
}

// Only * and ? are special. Remember the most recent * to avoid recursive
// backtracking and interpreting user-supplied strings as regular expressions.
function $strMatches(s, mask) {
  let i = 0, j = 0, star = -1, retry = 0;
  while (i < s.length) {
    if (mask[j] === "*") {
      star = j++;
      retry = i;
    } else if (mask[j] === "?" || mask[j] === s[i]) {
      i++;
      j++;
    } else if (star >= 0) {
      j = star + 1;
      i = ++retry;
    } else return false;
  }
  while (mask[j] === "*") j++;
  return j === mask.length;
}
function $strIsASCII(s) { return !/[^\x00-\x7f]/.test(s); }
function $strSameText(a, b) { return a.toLowerCase() === b.toLowerCase(); }
function $strCompare(a, b) { return a < b ? -1n : a > b ? 1n : 0n; }
function $strCompareText(a, b) { return $strCompare(a.toLowerCase(), b.toLowerCase()); }
function $strCompareLocale(a, b, locale = "en", sensitive = false) {
  const sensitivity = sensitive ? "variant" : "accent";
  try {
    return BigInt(Math.sign(a.localeCompare(b, locale, {sensitivity})));
  } catch (e) {
    if (!(e instanceof RangeError)) throw e;
    return sensitive ? $strCompare(a, b) : $strCompareText(a, b);
  }
}
function $strNormalize(s, form = "NFC") {
  form = form.toUpperCase();
  return s.normalize(/^NFK?[CD]$/.test(form) ? form : "NFC");
}
function $strStripAccents(s) { return s.normalize("NFD").replace(/\p{Mn}/gu, "").normalize("NFC"); }

function $strHTML(s) {
  const entities = {"&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&#39;", "\xa0":"&nbsp;"};
  return s.replace(/[&<>"'\xa0]/g, c => entities[c]);
}
function $strHTMLAttribute(s) {
  return s.replace(/[^a-zA-Z0-9\u0100-\uffff]/g, c => "&#" + c.charCodeAt(0) + ";");
}
function $strCSS(s) { return s.replace(/[^a-zA-Z0-9\u0100-\uffff]/g, c => "\\" + c); }
function $strJSON(s) { return JSON.stringify(s); }
function $strXML(line, column, s, mode = 0n) {
  const entities = {"&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&apos;"};
  return s.replace(/[&<>"'\x01-\x08\x0b\x0c\x0e-\x1f]/g, c => {
    if (entities[c]) return entities[c];
    if (mode === 0n) return "";
    const code = c.charCodeAt(0);
    if (mode === 1n) return "&#" + code + ";";
    throw new $ScriptError("Unsupported character #" + code, line, column);
  });
}

function $strByteSize(bytes) {
  const units = ["B", "kB", "MB", "GB", "TB"];
  let n = Number(bytes), i = 0;
  while (Math.abs(n) >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return $fixed(n, BigInt(Math.min(i, 2))) + " " + units[i];
}
const $strHex = $strBounded((n, width = 0n) => {
  return BigInt.asUintN(64, n).toString(16).toUpperCase().padStart(Number(width), "0");
});
const $strBin = $strBounded((n, width = 0n) => {
  const bits = BigInt.asUintN(64, n).toString(2);
  return n < 0n ? bits : bits.padStart(Number(width), "0");
});
function $strIntToStr(line, column, n, base) {
  if (base < 2n || base > 36n) {
    throw new $ScriptError("IntToStr() base must be between 2 and 36, got " + base, line, column);
  }
  return n.toString(Number(base));
}

// parseInt rounds to Number and stops at invalid digits. Accumulate in
// BigInt, rejecting invalid digits and overflow before the value can grow.
function $strParseInt(s, base = 10n) {
  if (base < 2n || base > 36n) return undefined;
  s = s.trim();
  const negative = s[0] === "-";
  const first = negative || s[0] === "+" ? 1 : 0;
  if (first >= s.length) return undefined;
  const limit = negative ? 9223372036854775808n : 9223372036854775807n;
  let n = 0n;
  for (let i = first; i < s.length; i++) {
    const code = s.charCodeAt(i);
    let digit;
    if (code >= 48 && code <= 57) digit = code - 48;
    else if (code >= 65 && code <= 90) digit = code - 55;
    else if (code >= 97 && code <= 122) digit = code - 87;
    else return undefined;
    if (digit >= base) return undefined;
    n = n * base + BigInt(digit);
    if (n > limit) return undefined;
  }
  return negative ? -n : n;
}
function $strUnhex(s) { return s.trim().replace(/^(?:0x|\$)/i, ""); }
function $strToInt(line, column, s, base) {
  if (base < 2n || base > 36n) {
    throw new $ScriptError("Invalid base for string to integer conversion (" + base + ")", line, column);
  }
  const n = $strParseInt(base === 16n ? $strUnhex(s) : s, base);
  if (n !== undefined) return n;
  const kind = base === undefined ? "integer value" : "64bit integer value in base " + base;
  throw new $ScriptError(JSON.stringify(s) + " is not a valid " + kind, line, column);
}
function $strToIntDef(line, column, s, fallback, base = 10n) {
  if (base < 2n || base > 36n) {
    throw new $ScriptError("StrToIntDef() base must be between 2 and 36, got " + base, line, column);
  }
  return $strParseInt(s, base) ?? fallback;
}
function $strHexToInt(line, column, s) {
  const n = $strParseInt($strUnhex(s), 16n);
  if (n !== undefined) return n;
  throw new $ScriptError(JSON.stringify(s) + " is not a valid hexadecimal number", line, column);
}
function $strTryInt(s, base, ref) {
  if (ref === undefined) {
    ref = base;
    base = 10n;
  }
  const n = $strParseInt(s, base);
  if (n === undefined) return false;
  ref.value = n;
  return true;
}
function $strToBool(s, fallback = false) {
  s = s.trim();
  if (/^(true|yes|y|t)$/i.test(s)) return true;
  if (/^(false|no|n|f)$/i.test(s)) return false;
  const n = $strParseInt(s);
  return n === undefined ? fallback : n !== 0n;
}
function $strParseFloat(s) {
  s = s.trim();
  if (/^nan$/i.test(s)) return NaN;
  if (/^[+-]?inf(?:inity)?$/i.test(s)) return s[0] === "-" ? -Infinity : Infinity;
  return $numeric(s, false);
}
// The JS target's StrToFloat returns NaN for invalid input. The Def/Try
// overloads distinguish this from a successfully parsed NaN.
function $strToFloat(s) { return $strParseFloat(s) ?? NaN; }
function $strToFloatDef(s, fallback) { return $strParseFloat(s) ?? fallback; }
function $strTryFloat(s, ref) {
  const n = $strParseFloat(s);
  if (n === undefined) return false;
  ref.value = n;
  return true;
}
function $strVarToFloatDef(v, fallback) {
  v = $variantPayload(v);
  if (v === $variantNil) return 0;
  if (typeof v === "string") return $strToFloatDef(v.replace(",", "."), fallback);
  if (v !== null && typeof v === "object") return fallback;
  return v === undefined ? fallback : Number(v);
}

// An array passed as one format argument contributes its elements, not the
// runtime's address cells, when converted to a string.
function $strArrayArgument(cells) {
  return cells?.map(cell => cell.value) ?? null;
}

// Format accepts an array of cells, including heterogeneous open arrays.
// Keep integer arguments as BigInt through both radix conversion and padding.
function $strFormat(format, cells) {
  const values = cells ?? [];
  let index = 0;
  const pattern = /%%|%([-+ #]*)(\d*)(?:\.(\d+))?([sdfvxXo])|%/g;
  const result = format.replace(pattern, (spec, flags, width, precision, verb) => {
    if (spec === "%%") return "%";
    if (spec === "%" || index >= values.length) throw new $ScriptError("[sprintf] invalid format");
    const value = $variantPayload(values[index++].value);
    const size = Number(width);
    const digits = precision === undefined ? undefined : Number(precision);
    if (size > 1000000 || digits > 1000000) throw new $ScriptError("[sprintf] invalid width or precision");
    let text;
    if (verb === "s" || verb === "v") {
      text = $text(value).slice(0, digits);
    } else {
      const zeroFill = width.startsWith("0") && !flags.includes("-") && (digits === undefined || verb === "f");
      text = $strFormatNumber(value, verb, flags, digits, zeroFill ? size : 0);
    }
    return flags.includes("-") ? text.padEnd(size) : text.padStart(size);
  });
  if (index !== values.length) throw new $ScriptError("[sprintf] invalid argument count");
  return result;
}

function $strFormatNumber(value, verb, flags, digits, width) {
  if (typeof value !== "bigint" && !(verb === "f" && typeof value === "number")) {
    const type = value === null ? "null" : Array.isArray(value) ? "array" : typeof value;
    throw new $ScriptError("[sprintf] expecting number but found " + type);
  }
  let prefix = value < 0 ? "-" : flags.includes("+") ? "+" : flags.includes(" ") ? " " : "";
  let text;
  if (verb === "f") {
    if (digits > 100) throw new $ScriptError("toFixed() digits argument must be between 0 and 100");
    text = Math.abs(Number(value)).toFixed(digits ?? 2);
  } else {
    const base = verb === "d" ? 10 : verb === "o" ? 8 : 16;
    text = (value < 0n ? -value : value).toString(base).padStart(digits ?? 0, "0");
    if (verb === "X") text = text.toUpperCase();
    if (flags.includes("#") && base === 16) prefix += "0" + verb;
    if (flags.includes("#") && base === 8 && text[0] !== "0") prefix += "0";
  }
  return prefix + text.padStart(width - prefix.length, "0");
}
