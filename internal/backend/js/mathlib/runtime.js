// The interpreter normalizes a negative zero remainder.
const $mathMod = (x, y) => x % y + 0;
const $mathMinInt = () => -9223372036854775808n;
const $mathMaxInt = () => 2147483647n; // MaxInt is High(Int32), even with 64-bit Integer.
const $mathAbsInt = x => x < 0n ? $i64(-x) : x;
const $mathOdd = x => (x & 1n) !== 0n;
const $mathUnsigned32 = x => BigInt.asUintN(32, x);
const $mathTestBit = (x, bit) => bit >= 0n && bit < 64n && $mathOdd(x >> bit);
const $mathClamp = (x, lo, hi) => x < lo ? lo : x > hi ? hi : x;

function $mathAbs(x, line, column) {
  x = $variantPayload(x);
  if (typeof x === "bigint") return $mathAbsInt(x);
  if (typeof x === "number") return Math.abs(x);
  throw new $ScriptError("Abs() expects Integer or Float, got VARIANT", line, column);
}

function $mathSqr(x, line, column) {
  x = $variantPayload(x);
  if (typeof x === "bigint") return $i64(x * x);
  if (typeof x === "number") return x * x;
  throw new $ScriptError("Sqr() expects Integer or Float, got VARIANT", line, column);
}

function $mathRound(x, line, column) {
  x = $variantPayload(x);
  if (typeof x === "bigint") return x;
  if (typeof x === "number") return $round(x);
  throw new $ScriptError("Round() expects Integer or Float as argument, got " + $mathType(x), line, column);
}

function $mathType(x) {
  if (x === $variantNil) return "NIL";
  switch (typeof x) {
    case "bigint": return "INTEGER";
    case "number": return "FLOAT";
    case "string": return "STRING";
    case "boolean": return "BOOLEAN";
    default: return "UNASSIGNED";
  }
}

// Min and Max choose the right operand on ties and unordered comparisons.
// Compare integer pairs exactly, promoting both operands for mixed pairs.
function $mathExtremum(a, b, min, line, column) {
  a = $variantPayload(a);
  b = $variantPayload(b);
  if ((typeof a !== "number" && typeof a !== "bigint") ||
      (typeof b !== "number" && typeof b !== "bigint")) {
    const name = min ? "Min" : "Max";
    throw new $ScriptError(name + "() expects Integer or Float arguments, got " +
      $mathType(a) + " and " + $mathType(b), line, column);
  }
  if (typeof a !== typeof b) {
    a = Number(a);
    b = Number(b);
  }
  return (min ? a < b : a > b) ? a : b;
}

const $mathMin = (a, b, line, column) => $mathExtremum(a, b, true, line, column);
const $mathMax = (a, b, line, column) => $mathExtremum(a, b, false, line, column);

function $mathCompare(a, b) {
  if (typeof a !== typeof b) {
    a = Number(a);
    b = Number(b);
  }
  return a < b ? -1n : a === b ? 0n : 1n;
}

function $mathPopCount(x) {
  let count = 0n;
  for (x = BigInt.asUintN(64, x); x !== 0n; x &= x - 1n) ++count;
  return count;
}

function $mathFactorial(x, line, column) {
  if (x < 0n) throw new $ScriptError("Factorial() expects non-negative integer, got " + x, line, column);
  if (x > 20n) throw new $ScriptError("Factorial() overflow: " + x + "! is too large for Integer", line, column);
  let result = 1n;
  for (let i = 2n; i <= x; ++i) result *= i;
  return result;
}

function $mathGcd(a, b) {
  a = $mathAbsInt(a);
  b = $mathAbsInt(b);
  while (b !== 0n) [a, b] = [b, a % b];
  return a;
}

function $mathLcm(a, b) {
  if (a === 0n || b === 0n) return 0n;
  return $i64(($mathAbsInt(a) / $mathGcd(a, b)) * $mathAbsInt(b));
}

function $mathLeastFactor(n) {
  if (n <= 0n) return 0n;
  if (n % 2n === 0n) return 2n;
  if (n % 3n === 0n) return 3n;
  const limit = BigInt(Math.floor(Math.sqrt(Number(n))));
  for (let i = 5n; i <= limit; i += 6n) {
    if (n % i === 0n) return i;
    if (n % (i + 2n) === 0n) return i + 2n;
  }
  return n;
}

const $mathIsPrime = n => n >= 2n && $mathLeastFactor(n) === n;
const $mathFrac = x => x % 1;
const $mathFloor = x => $trunc(Math.floor(x));
const $mathCeil = x => $trunc(Math.ceil(x));
const $mathSign = x => x > 0 ? 1n : x < 0 ? -1n : 0n;
const $mathInfinity = () => Infinity;
const $mathNaN = () => NaN;
const $mathIsInfinite = x => Math.abs(x) === Infinity;
const $mathDegToRad = x => x * Math.PI / 180;
const $mathRadToDeg = x => x * 180 / Math.PI;

function $mathPower(x, y) {
  // math.Pow differs from Math.pow for 1^NaN and (+/-1)^(+/-Inf).
  if (x === 1 || (x === -1 && $mathIsInfinite(y))) return 1;
  return Math.pow(x, y);
}

function $mathIntPower(x, n) {
  if (n < 0n) {
    x = 1 / x;
    n = -n;
  }
  let result = 1;
  while (n > 0n) {
    if ($mathOdd(n)) result *= x;
    x *= x;
    n >>= 1n;
  }
  return result;
}

function $mathLn(x, line, column) {
  if (x <= 0) throw new $ScriptError("Ln() of non-positive number (" + $fixed(x, 6n) + ")", line, column);
  return Math.log(x);
}

function $mathLog2(x, line, column) {
  if (x <= 0) throw new $ScriptError("Log2() of non-positive number (" + $fixed(x, 6n) + ")", line, column);
  return Math.log2(x);
}

function $mathLog10(x, line, column) {
  if (x <= 0) throw new $ScriptError("Log10() argument must be positive, got " + $fixed(x, 6n), line, column);
  return Math.log10(x);
}

function $mathLogN(base, x, line, column) {
  if (x <= 0) throw new $ScriptError("LogN() second argument must be positive, got " + $fixed(x, 6n), line, column);
  if (base <= 0 || base === 1) {
    throw new $ScriptError("LogN() base must be positive and not equal to 1, got " + $fixed(base, 6n), line, column);
  }
  return Math.log(x) / Math.log(base);
}

function $mathCoTan(x, line, column) {
  const t = Math.tan(x);
  if (t === 0) throw new $ScriptError("CoTan() undefined at x=" + $fixed(x, 6n) + " (division by zero)", line, column);
  return 1 / t;
}

function $mathArcSin(x, line, column) {
  if (Math.abs(x) > 1) throw new $ScriptError("ArcSin() argument must be in [-1, 1], got " + $fixed(x, 6n), line, column);
  return Math.asin(x);
}

function $mathArcCos(x, line, column) {
  if (Math.abs(x) > 1) throw new $ScriptError("ArcCos() argument must be in [-1, 1], got " + $fixed(x, 6n), line, column);
  return Math.acos(x);
}

function $mathArcCosh(x, line, column) {
  if (x < 1) throw new $ScriptError("ArcCosh() argument must be >= 1, got " + $fixed(x, 6n), line, column);
  return Math.acosh(x);
}

function $mathArcTanh(x, line, column) {
  if (Math.abs(x) >= 1) throw new $ScriptError("ArcTanh() argument must be in (-1, 1), got " + $fixed(x, 6n), line, column);
  return Math.atanh(x);
}

function $mathHaversine(lat1, lon1, lat2, lon2, radius = 6371) {
  const scale = Math.PI / 180;
  const a = lat1 * scale, b = lat2 * scale;
  const dLat = Math.sin((b - a) / 2);
  const dLon = Math.sin((lon2 * scale - lon1 * scale) / 2);
  const h = dLat * dLat + Math.cos(a) * Math.cos(b) * dLon * dLon;
  return radius * (2 * Math.atan2(Math.sqrt(h), Math.sqrt(1 - h)));
}

// DWScript's generator has unsigned 64-bit state, private to this execution.
// Its externally visible seed is xor-ed with DefaultRandSeed (runtime/random.go).
const $mathDefaultSeed = 88172645463325252n;
let $mathState = $mathDefaultSeed;
let $mathSeedBase = 0n;

function $mathSetRandSeed(seed) {
  $mathState = BigInt.asUintN(64, seed ^ $mathDefaultSeed) || $mathDefaultSeed;
}

function $mathRandSeed() {
  return $i64($mathState ^ $mathDefaultSeed);
}

function $mathRandomize() {
  const x = BigInt(Date.now()) ^ $mathSeedBase;
  $mathSeedBase = BigInt.asUintN(64, x ^ (x << 40n));
  $mathState = $mathSeedBase || $mathDefaultSeed;
}

function $mathRandom() {
  let x = $mathState;
  x = BigInt.asUintN(64, x ^ (x << 13n));
  x ^= x >> 17n;
  $mathState = BigInt.asUintN(64, x ^ (x << 5n));
  return Number($mathState >> 1n) / (2 ** 63);
}

function $mathRandomInt(max, line, column) {
  if (max <= 0n) throw new $ScriptError("RandomInt() expects max > 0, got " + max, line, column);
  return $trunc($mathRandom() * Number(max));
}

function $mathRandG(mean = 0, stdDev = 1) {
  let x, n;
  do {
    x = 2 * $mathRandom() - 1;
    const y = 2 * $mathRandom() - 1;
    n = x * x + y * y;
  } while (n >= 1 || n === 0);
  return Math.sqrt(-2 * Math.log(n) / n) * x * stdDev + mean;
}
