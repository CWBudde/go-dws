// Canonical sets are immutable lists of half-open interval boundaries.
// Toggling membership at each endpoint makes even a full 64-bit range
// cheap to combine without expanding it into individual elements.
function $set(bounds) {
  bounds[$setTag] = true;
  return Object.freeze(bounds);
}
const $emptySet = $set([]);

function $setRange(a, b) {
  let lo = BigInt(a), hi = BigInt(b);
  if (lo > hi) [lo, hi] = [hi, lo];
  if (hi < 0n) return $emptySet;
  return $set([lo < 0n ? 0n : lo, hi + 1n]);
}

function $setContains(set, value) {
  let low = 0, high = set.length;
  while (low < high) {
    const mid = Math.floor((low + high) / 2);
    if (set[mid] > value) high = mid;
    else low = mid + 1;
  }
  return low % 2 !== 0;
}

function $setCombine(a, b, op) {
  const result = [];
  let i = 0, j = 0;
  while (i < a.length || j < b.length) {
    const x = j === b.length || i < a.length && a[i] < b[j] ? a[i] : b[j];
    if (a[i] === x) i++;
    if (b[j] === x) j++;
    const left = i % 2 === 1, right = j % 2 === 1;
    const inside = op === "set.add" ? left || right : op === "set.mul" ? left && right : left && !right;
    if (inside !== (result.length % 2 === 1)) result.push(x);
  }
  return $set(result);
}

function $setUpdate(set, value, include) {
  return $setCombine(set, $setRange(value, value), include ? "set.add" : "set.sub");
}
function $setEqual(a, b) {
  return a.length === b.length && a.every((x, i) => x === b[i]);
}
function $setSubset(a, b, reverse) {
  return (reverse ? $setCombine(b, a, "set.sub") : $setCombine(a, b, "set.sub")).length === 0;
}

function $setFromInt(mask) {
  const bounds = [];
  for (let i = 0n; i < 64n; i++) {
    if (((mask >> i) & 1n) !== BigInt(bounds.length % 2)) bounds.push(i);
  }
  if (bounds.length % 2) bounds.push(64n);
  return $set(bounds);
}

function $setMask(set) {
  let mask = 0n;
  for (let i = 0; i < set.length && set[i] < 64n; i += 2) {
    const end = set[i + 1] > 64n ? 64n : set[i + 1];
    mask |= (1n << end) - (1n << set[i]);
  }
  return $i64(mask);
}

function $setWords(set, line, column) {
  const count = ((set.at(-1) ?? 0n) + 31n) / 32n;
  if (count > 0xffffffffn) throw new $ScriptError("Array length too large", line, column);
  const words = new Array(Number(count) || 1).fill(0);
  for (let i = 0; i < set.length; i += 2) {
    const start = Number(set[i]), last = Number(set[i + 1] - 1n);
    const left = Math.floor(start / 32), right = Math.floor(last / 32);
    const lowMask = -1 << (start % 32), highMask = -1 >>> (31 - last % 32);
    if (left === right) words[left] |= lowMask & highMask;
    else {
      words[left] |= lowMask;
      words.fill(-1, left + 1, right);
      words[right] |= highMask;
    }
  }
  return words;
}

function $setItems(set, boolean, line, column) {
  const cells = [];
  for (let i = 0; i < set.length; i += 2) {
    if (set[i + 1] - set[i] > 0xffffffffn - BigInt(cells.length)) {
      throw new $ScriptError("Array length too large", line, column);
    }
    for (let n = set[i]; n < set[i + 1]; n++) cells.push({value: boolean ? !!n : n});
  }
  return cells;
}

function $setFromArray(cells) {
  const sorted = (cells ?? []).map(cell => BigInt(cell.value)).sort((a, b) => a < b ? -1 : a > b ? 1 : 0);
  const bounds = [];
  for (const n of sorted) {
    if (n < 0n || n < bounds.at(-1)) continue;
    if (n === bounds.at(-1)) bounds[bounds.length - 1]++;
    else bounds.push(n, n + 1n);
  }
  return $set(bounds);
}

// Keys traverses the actual bucket table. Match internal/interp/runtime's
// DWSHashCode, including xxHash32 over little-endian UTF-16 for strings.
function $rotl32(x, n) { return x << n | x >>> (32 - n); }
function $stringHash(s) {
  const p1 = 2654435761, p2 = 2246822519, p3 = 3266489917, p4 = 668265263, p5 = 374761393;
  const word = i => s.charCodeAt(i) | s.charCodeAt(i + 1) << 16;
  const round = (v, i) => Math.imul($rotl32(v + Math.imul(word(i), p2), 13), p1);
  let i = 0, h = p5;
  if (s.length >= 8) {
    let a = p1 + p2, b = p2, c = 0, d = -p1;
    for (; i + 8 <= s.length; i += 8) {
      a = round(a, i);
      b = round(b, i + 2);
      c = round(c, i + 4);
      d = round(d, i + 6);
    }
    h = $rotl32(a, 1) + $rotl32(b, 7) + $rotl32(c, 12) + $rotl32(d, 18);
  }
  h += 2 * s.length;
  for (; i + 2 <= s.length; i += 2) h = Math.imul($rotl32(h + Math.imul(word(i), p3), 17), p4);
  if (i < s.length) {
    const unit = s.charCodeAt(i);
    h = Math.imul($rotl32(h + Math.imul(unit & 255, p5), 11), p1);
    h = Math.imul($rotl32(h + Math.imul(unit >>> 8, p5), 11), p1);
  }
  h = Math.imul(h ^ h >>> 15, p2);
  h = Math.imul(h ^ h >>> 13, p3);
  return h ^ h >>> 16;
}

const $identityHashes = new WeakMap();
let $nextIdentity = 0;
const $floatBits = new DataView(new ArrayBuffer(8));
function $intMix(n) { return Math.imul($rotl32(Math.imul(n, 0xcc9e2d51), 15), 0x1b873593); }
function $elementHash(x) {
  x = $variantPayload(x);
  // Like the evaluator, distribute JSON keys by their text. Equal
  // members of one document then share an entry.
  if ($isJSONValue(x)) return $stringHash($text(x));
  if (typeof x === "string") return $stringHash(x);
  if (typeof x === "number") {
    $floatBits.setFloat64(0, x);
    x = $floatBits.getBigInt64(0);
  }
  if (typeof x === "bigint") {
    const lo = Number(BigInt.asIntN(32, x));
    return (($intMix(lo) + 0xe6546b64) ^ $intMix(Number(x >> 32n))) || 1;
  }
  if (x?.[$inlineTag]) return $inlineHash(x);
  if (x?.[$setTag]) return $stringHash(x.join(","));
  let id = x ? 255 : 0;
  if (x && typeof x === "object") {
    if (!$identityHashes.has(x)) $identityHashes.set(x, ++$nextIdentity);
    id = $identityHashes.get(x);
  }
  return (($intMix(id) + 0xe6546b64) | 0) || 1;
}

function $inlineHash(cells) {
  let h = 2166136261;
  for (const cell of cells) h = Math.imul(h ^ $elementHash(cell.value), 16777619);
  return h;
}

function $mapHash(key) {
  const h = key?.[$inlineTag] ? $inlineHash(key) : Math.imul(2166136261 ^ $elementHash(key), 16777619);
  return h || 2166136261;
}

class $Assoc {
  constructor() {
    this.buckets = [];
    this.length = 0;
  }
  clear(final = false) {
    // Detach first so a destructor that accesses the map cannot release
    // an entry twice. Binding teardown releases all keys before values.
    const old = this.buckets;
    this.buckets = [];
    this.length = 0;
    if (final) {
      for (const entry of old) if (entry) $release(entry.key);
    }
    for (const entry of old) {
      if (!entry) continue;
      $release(entry.value);
      if (!final) $release(entry.key);
    }
  }

  find(key, hash) {
    const mask = this.buckets.length - 1;
    let i = hash & mask;
    while (this.buckets[i]) {
      const entry = this.buckets[i];
      if (hash === entry.hash && $elementEqual(key, entry.key)) break;
      i = (i + 1) & mask;
    }
    return i;
  }

  grow() {
    const old = this.buckets;
    this.buckets = new Array(old.length * 2 || 32);
    for (const entry of old) {
      if (entry) this.buckets[this.find(entry.key, entry.hash)] = entry;
    }
  }

  lookup(key, hash) {
    return this.length ? this.buckets[this.find(key, hash)] : undefined;
  }
  contains(key) { return this.lookup(key, $mapHash(key)) !== undefined; }
  keys() {
    const result = [];
    for (const entry of this.buckets) {
      if (entry) result.push({value: $clone(entry.key)});
    }
    return result;
  }

  put(key, hash, value) {
    if (this.length * 16 >= this.buckets.length * 11) this.grow();
    const i = this.find(key, hash);
    const previous = this.buckets[i];
    $retain(value);
    if (previous) {
      const old = previous.value;
      previous.value = value;
      $release(old);
    } else {
      $retain(key);
      this.length++;
      this.buckets[i] = {key, hash, value};
    }
  }

  delete(key) {
    if (!this.length) return false;
    const buckets = this.buckets, mask = buckets.length - 1;
    let gap = this.find(key, $mapHash(key));
    const removed = buckets[gap];
    if (!removed) return false;
    // Shift an entry back only when the hole lies on its probe path.
    for (let i = (gap + 1) & mask; buckets[i]; i = (i + 1) & mask) {
      const start = buckets[i].hash & mask;
      if (((gap - start) & mask) < ((i - start) & mask)) {
        buckets[gap] = buckets[i];
        gap = i;
      }
    }
    buckets[gap] = undefined;
    this.length--;
    $release(removed.value);
    $release(removed.key);
    return true;
  }
}

// The address owns a snapshot of the key, never a bucket index. Re-probe
// on every access so aliases remain live across growth, deletion and clear.
function $mapSlot(map, key, init, line, column) {
  key = $clone(key);
  const hash = $mapHash(key);
  function put(value) {
    if (!map) throw new $ScriptError("Cannot write to nil associative array", line, column);
    map.put(key, hash, value);
  }
  return {
    managed: true,
    get value() {
      const entry = map?.lookup(key, hash);
      if (entry) return entry.value;
      const value = init();
      // A reference-valued default may be mutated after the load (e.g.
      // map[k].Add). Commit that default only on its first mutation.
      if ((Array.isArray(value) && !value[$inlineTag] && !value[$setTag]) || value instanceof $Assoc) {
        let pending = true;
        const proxy = new Proxy(value, {
          set(target, prop, next) {
            if (pending) {
              pending = false;
              if (!map?.contains(key)) put(proxy);
            }
            return Reflect.set(target, prop, next);
          }
        });
        return proxy;
      }
      return value;
    },
    set value(v) { put(v); },
    writable() {
      const entry = map?.lookup(key, hash);
      if (entry) return entry.value;
      const value = init();
      put(value);
      return value;
    }
  };
}

// Ordinals need not be consecutive. Preserve all aliases for lookup and
// declaration-order stepping, but use the first declared name for display.
function $enumLayout(entries) {
  const names = new Map(), values = new Map(), order = [];
  for (const [ordinal, name] of entries) {
    if (!names.has(ordinal)) names.set(ordinal, name);
    values.set(name.toLowerCase(), ordinal);
    order.push(ordinal);
  }
  return {names, values, order};
}

function $enumByName(type, name) {
  const normalized = name.toLowerCase();
  const parts = normalized.split(".");
  return type.values.get(parts.length === 2 ? parts[1] : normalized) ?? 0n;
}

function $enumStep(type, op, value, delta, line, column) {
  const index = type.order.indexOf(value);
  if (index < 0) throw new $ScriptError("Invalid enum ordinal " + value, line, column);
  const inc = op === "enum.inc", dec = op === "enum.dec";
  if ((inc || dec) && delta !== 1n) {
    throw new $ScriptError((inc ? "Inc" : "Dec") + "() with delta not supported for enum types", line, column);
  }
  const position = BigInt(index) + (dec || op === "enum.pred" ? -delta : delta);
  const name = op === "enum.pred" ? "Pred" : "Succ";
  if (position < 0n) {
    throw new $ScriptError(dec ? "Dec() cannot decrement enum below its minimum value"
      : name + "() cannot get predecessor of minimum enum value", line, column);
  }
  if (position >= type.order.length) {
    throw new $ScriptError(inc ? "Inc() cannot increment enum beyond its maximum value"
      : name + "() cannot get successor of maximum enum value", line, column);
  }
  return type.order[position];
}
