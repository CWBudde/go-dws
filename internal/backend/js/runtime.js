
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
  if (typeof x === "number") return $round(x);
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
  if (typeof x !== "string") return Number(x ?? 0);
  const s = x.trimStart();
  if (/^nan/i.test(s)) return NaN;
  if (/^[+-]?inf/i.test(s)) return s[0] === "-" ? -Infinity : Infinity;
  const n = $numeric(s, true);
  if (n !== undefined) return n;
  throw new $ScriptError("cannot convert string '" + x + "' to Float", line, column);
}

function $truthy(x) {
  return typeof x === "number" ? x !== 0 : !!x;
}

function $boolean(x) {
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
