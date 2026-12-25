// TDateTime counts civil days from 1899-12-30. Use UTC accessors on the
// calendar throughout, applying the host timezone only at explicit boundaries.
const $dtDayMS = 86400000;
const $dtEpoch = 25569;
const $dtSettings = {
  ShortDateFormat: "yyyy-mm-dd", LongDateFormat: "yyyy-mm-dd",
  ShortTimeFormat: "hh:nn", LongTimeFormat: "hh:nn:ss",
  TimeAMString: "AM", TimePMString: "PM", Zone: 1n
};
const $dtFormatSettings = {};
for (const field of Object.keys($dtSettings)) {
  $dtFormatSettings[field] = () => $dtSettings[field];
  $dtFormatSettings["Set" + field] = value => { $dtSettings[field] = value; };
}
const $dtUTC = zone => zone === 2n || (zone !== 1n && $dtSettings.Zone === 2n);
const $dtRound = n => Math.sign(n) * Math.round(Math.abs(n));
function $dtPad(n, width = 2) {
  const digits = String(n);
  return n < 0 ? "-" + digits.slice(1).padStart(width - 1, "0") : digits.padStart(width, "0");
}

// Validate both the input and any derived dates before toISOString or
// BigInt can throw a native RangeError. For helpers without explicit
// coordinates the emitter records the calling builtin's location.
function $dtCheck(date, line, column) {
  if (!Number.isFinite(date.getTime())) {
    const frame = $frames[$callDepth];
    throw new $ScriptError("Invalid date/time", line ?? frame.line, column ?? frame.column);
  }
  return date;
}

// Negative dates use a truncated day and an absolute time fraction.
// Round once before splitting, so boundary values carry to the next day.
function $dtCivil(dt, line, column) {
  const ms = $dtRound(dt * $dtDayMS);
  const date = new Date((Math.trunc(ms / $dtDayMS) - $dtEpoch) * $dtDayMS + Math.abs(ms % $dtDayMS));
  return $dtCheck(date, line, column);
}

function $dtValue(date) {
  $dtCheck(date);
  const days = Math.floor(date.getTime() / $dtDayMS);
  const fraction = (date.getTime() - days * $dtDayMS) / $dtDayMS;
  const day = days + $dtEpoch;
  return day < 0 ? day - fraction : day + fraction;
}

// setUTCFullYear avoids Date.UTC's implicit 1900 offset for years 1..99.
function $dtCalendar(y, m, d, h = 0, n = 0, s = 0, z = 0) {
  const date = new Date(0);
  date.setUTCFullYear(y, m - 1, d);
  date.setUTCHours(h, n, s, z);
  return date;
}

function $dtLocalDateTimeToUTCDateTime(dt) {
  const civil = $dtCivil(dt), local = new Date(0);
  local.setFullYear(civil.getUTCFullYear(), civil.getUTCMonth(), civil.getUTCDate());
  local.setHours(civil.getUTCHours(), civil.getUTCMinutes(), civil.getUTCSeconds(), civil.getUTCMilliseconds());
  return $dtValue(local);
}

function $dtLocalValue(d) {
  return $dtValue($dtCalendar(d.getFullYear(), d.getMonth() + 1, d.getDate(),
    d.getHours(), d.getMinutes(), d.getSeconds(), d.getMilliseconds()));
}

const $dtUTCDateTimeToLocalDateTime = (dt, line, column) => $dtLocalValue($dtCivil(dt, line, column));
const $dtNow = () => $dtLocalValue(new Date());
const $dtDate = () => Math.trunc($dtNow());
const $dtTime = () => $dtNow() % 1;
const $dtUTCDateTime = () => $dtValue(new Date());
const $dtUnixTime = () => BigInt(Math.round(Date.now() / 1000));
const $dtUnixTimeMSec = () => BigInt(Date.now());
const $dtUnixTimeToDateTime = t => t / 86400 + $dtEpoch;
const $dtUnixTimeMSecToDateTime = t => Number(t) / $dtDayMS + $dtEpoch;
const $dtDateTimeToUnixTime = dt => $i64($trunc($dtRound(dt * 86400)) - 2209161600n);
const $dtDateTimeToUnixTimeMSec = dt => $i64($trunc($dtRound(dt * $dtDayMS)) - 2209161600000n);
const $dtLocalDateTimeToUnixTime = dt => $dtDateTimeToUnixTime($dtLocalDateTimeToUTCDateTime(dt));
const $dtUnixTimeToLocalDateTime = t => $dtUTCDateTimeToLocalDateTime($dtUnixTimeToDateTime(Number(t)));

function $dtSleep(line, column, millis) {
  if (millis > 9223372036854n) {
    throw new $ScriptError("Sleep() delay exceeds the maximum of 9223372036854 milliseconds, got " + millis, line, column);
  }
  if (millis > 0n) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, Number(millis));
}

function $dtValidDate(y, m, d) {
  return y >= 1 && y <= 9999 && m >= 1 && m <= 12 && d >= 1 &&
    d <= $dtCalendar(y, m + 1, 0).getUTCDate();
}

function $dtValidTime(h, n, s, z) {
  return h >= 0 && h < 24 && n >= 0 && n < 60 && s >= 0 && s < 60 && z >= 0 && z < 1000;
}

function $dtEncode(y, m, d, h, n, s, z, zone) {
  if (!$dtValidDate(y, m, d) || !$dtValidTime(h, n, s, z)) return undefined;
  const dt = $dtValue($dtCalendar(y, m, d, h, n, s, z));
  return $dtUTC(zone) ? $dtLocalDateTimeToUTCDateTime(dt) : dt;
}

function $dtEncodeDate(line, column, y, m, d, zone) {
  const dt = $dtEncode(Number(y), Number(m), Number(d), 0, 0, 0, 0, zone);
  if (dt === undefined) {
    throw new $ScriptError("EncodeDate() invalid date: " + y + "-" + $dtPad(m) + "-" + $dtPad(d), line, column);
  }
  return dt;
}

function $dtEncodeTime(line, column, h, n, s, z) {
  if (!$dtValidTime(h, n, s, z)) {
    throw new $ScriptError("EncodeTime() invalid time: " + $dtPad(h) + ":" + $dtPad(n) +
      ":" + $dtPad(s) + "." + $dtPad(z, 3), line, column);
  }
  return Number(((h * 60n + n) * 60n + s) * 1000n + z) / $dtDayMS;
}

function $dtEncodeDateTime(line, column, y, m, d, h, n, s, z, zone) {
  const dt = $dtEncode(Number(y), Number(m), Number(d), Number(h), Number(n), Number(s), Number(z), zone);
  if (dt === undefined) throw new $ScriptError("EncodeDateTime() invalid date/time", line, column);
  return dt;
}

function $dtIncMonth(dt, count = 1n) {
  const date = $dtCivil(dt);
  const day = date.getUTCDate();
  const month = date.getUTCMonth() + Number(count);
  date.setUTCMonth(month + 1, 0);
  date.setUTCDate(Math.min(day, date.getUTCDate()));
  return $dtValue(date);
}

const $dtIncYear = (dt, n = 1n) => $dtIncMonth(dt, 12n * n);
const $dtIncWeek = (dt, n = 1n) => dt + 7 * Number(n);
const $dtIncDay = (dt, n = 1n) => dt + Number(n);
const $dtIncHour = (dt, n = 1n) => dt + Number(n) / 24;
const $dtIncMinute = (dt, n = 1n) => dt + Number(n) / 1440;
const $dtIncSecond = (dt, n = 1n) => dt + Number(n) / 86400;
const $dtIncMilliSecond = (dt, n = 1n) => dt + Number(n) / $dtDayMS;
const $dtDaysBetween = (a, b) => $trunc(Math.abs(a - b));
const $dtHoursBetween = (a, b) => $trunc(Math.abs(a - b) * 24);
const $dtMinutesBetween = (a, b) => $trunc(Math.abs(a - b) * 1440);
const $dtSecondsBetween = (a, b) => $trunc(Math.abs(a - b) * 86400);

const $dtDecode = {
  Year: dt => BigInt($dtCivil(dt).getUTCFullYear()),
  Month: dt => BigInt($dtCivil(dt).getUTCMonth() + 1),
  Day: dt => BigInt($dtCivil(dt).getUTCDate())
};
const $dtHourOf = dt => BigInt($dtCivil(dt).getUTCHours());
const $dtMinuteOf = dt => BigInt($dtCivil(dt).getUTCMinutes());
const $dtSecondOf = dt => BigInt($dtCivil(dt).getUTCSeconds());
const $dtMilliSecondOf = dt => BigInt($dtCivil(dt).getUTCMilliseconds());
const $dtDayOfWeek = dt => BigInt($dtCivil(dt).getUTCDay() + 1);
const $dtDayOfTheWeek = dt => BigInt($dtCivil(dt).getUTCDay() || 7);
const $dtIsLeapYear = y => y % 400n === 0n || (y % 4n === 0n && y % 100n !== 0n);

// Only these calendar helpers treat zero as a request for the current day.
const $dtOrToday = dt => dt === 0 ? $dtDate() : dt;
const $dtYearOf = dt => $dtDecode.Year($dtOrToday(dt));
const $dtMonthOf = dt => $dtDecode.Month($dtOrToday(dt));
const $dtMonthOfYear = $dtMonthOf;
const $dtDayOf = dt => $dtDecode.Day($dtOrToday(dt));
const $dtDayOfMonth = $dtDayOf;
const $dtFirstDayOfYear = dt => $dtValue($dtCalendar(Number($dtYearOf(dt)), 1, 1));
const $dtFirstDayOfNextYear = dt => $dtValue($dtCalendar(Number($dtYearOf(dt)) + 1, 1, 1));
const $dtFirstDayOfMonth = dt => $dtValue($dtCalendar(Number($dtYearOf(dt)), Number($dtMonthOf(dt)), 1));
const $dtFirstDayOfNextMonth = dt => $dtIncMonth($dtFirstDayOfMonth(dt));
const $dtDayOfYear = dt => BigInt(Math.trunc($dtOrToday(dt)) - $dtFirstDayOfYear(dt) + 1);

function $dtFirstDayOfWeek(dt) {
  dt = $dtOrToday(dt);
  return Math.trunc(dt) - Number($dtDayOfTheWeek(dt)) + 1;
}

// ISO weeks are assigned to the year containing their Thursday.
function $dtWeekNumber(dt) {
  const thursday = $dtFirstDayOfWeek(dt) + 3;
  const start = $dtValue($dtCalendar(Number($dtDecode.Year(thursday)), 1, 1));
  return BigInt(Math.floor((thursday - start) / 7) + 1);
}

const $dtYearOfWeek = dt => $dtDecode.Year($dtFirstDayOfWeek(dt) + 3);
const $dtDateToWeekNumber = $dtWeekNumber;
const $dtDateToYearOfWeek = $dtYearOfWeek;

const $dtMonths = ["January", "February", "March", "April", "May", "June", "July", "August",
  "September", "October", "November", "December"];
const $dtDays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

// Quoted text is literal. An m or mm following hours (even with a separator)
// denotes minutes. A trailing meridiem marker changes the preceding hour.
function $dtTokens(format) {
  const pattern = /"([^"]*)"?|'([^']*)'?|(?:ampm|am\/pm|a\/p)$|uuu|[dD]{1,4}|[mM]{1,4}|[yY]{4}|[yY]{2}|[hH]{1,2}|[nN]{1,2}|[sS]{1,2}|[zZ]{3}|[zZ]|([\s\S])/g;
  const tokens = [];
  let previous, hour;
  for (const match of format.matchAll(pattern)) {
    const literal = match[1] ?? match[2] ?? match[3];
    if (literal !== undefined) {
      tokens.push({literal});
      continue;
    }
    let code = match[0].toLowerCase();
    if (previous === "h" && (code === "m" || code === "mm")) code = "n".repeat(code.length);
    const token = {code};
    previous = code[0];
    if (previous === "h") hour = token;
    if (previous === "a" && hour) hour.twelve = true;
    tokens.push(token);
  }
  return tokens;
}

function $dtOffset(dt) {
  const offset = Math.round((dt - $dtLocalDateTimeToUTCDateTime(dt)) * 1440);
  const minutes = Math.abs(offset) % 60;
  return "UTC" + (offset < 0 ? "-" : "+") + Math.floor(Math.abs(offset) / 60) +
    (minutes ? ":" + $dtPad(minutes) : "");
}

function $dtFormatDateTime(line, column, format, dt, zone) {
  if (format === "") return "";
  if (dt < -693592 || dt > 2146790052) throw new $ScriptError("Invalid date/time", line, column);
  if ($dtUTC(zone) && Math.abs(dt) >= 1) dt = $dtUTCDateTimeToLocalDateTime(dt, line, column);
  const date = $dtCivil(dt, line, column);
  const h = date.getUTCHours();
  const am = h >= 1 && h <= 12;
  const values = {
    y: date.getUTCFullYear(), m: date.getUTCMonth() + 1, d: date.getUTCDate(),
    h, n: date.getUTCMinutes(), s: date.getUTCSeconds(), z: date.getUTCMilliseconds()
  };
  return $dtTokens(format).map(({code, literal, twelve}) => {
    if (literal !== undefined) return literal;
    switch (code) {
      case "ddd": return $dtDays[date.getUTCDay()].slice(0, 3);
      case "dddd": return $dtDays[date.getUTCDay()];
      case "mmm": return $dtMonths[date.getUTCMonth()].slice(0, 3);
      case "mmmm": return $dtMonths[date.getUTCMonth()];
      case "yy": return $dtPad(values.y % 100);
      case "ampm": return am ? $dtSettings.TimeAMString : $dtSettings.TimePMString;
      case "am/pm": return am ? "am" : "pm";
      case "a/p": return am ? "a" : "p";
      case "uuu": return $dtOffset(dt);
      default: return $dtPad(twelve ? h % 12 || 12 : values[code[0]], code.length);
    }
  }).join("");
}

const $dtDateToStr = (l, c, dt, zone) => $dtFormatDateTime(l, c, $dtSettings.ShortDateFormat, dt, zone);
const $dtTimeToStr = (l, c, dt, zone) => $dtFormatDateTime(l, c, $dtSettings.LongTimeFormat, dt, zone);
const $dtDateTimeToStr = (l, c, dt, zone) =>
  $dtFormatDateTime(l, c, $dtSettings.ShortDateFormat + " " + $dtSettings.LongTimeFormat, dt, zone);

// Consume fields directly. No part of a caller-supplied format becomes a
// regular expression. A failure is distinct from a successful zero date.
function $dtTryParse(format, text, zone) {
  const fields = {y: 0, m: 0, d: 0, h: 0, n: 0, s: 0, z: 0};
  const tokens = $dtTokens(format);
  let p = 0, pm;
  for (let i = 0; i < tokens.length; ++i) {
    const {code, literal} = tokens[i];
    if (literal !== undefined) {
      if (!text.startsWith(literal, p)) return undefined;
      p += literal.length;
      continue;
    }
    const key = code[0];
    if (key === "a" || ((key === "d" || key === "m") && code.length >= 3)) {
      let names;
      if (key === "a") {
        names = code === "ampm" ? [$dtSettings.TimeAMString, $dtSettings.TimePMString] :
          code === "a/p" ? ["a", "p"] : ["am", "pm"];
      } else {
        names = key === "d" ? $dtDays : $dtMonths;
        if (code.length === 3) names = names.map(name => name.slice(0, 3));
      }
      const index = names.findIndex(name => text.slice(p, p + name.length).toLowerCase() === name.toLowerCase());
      if (index < 0) return undefined;
      p += names[index].length;
      if (key === "m") fields.m = index + 1;
      if (key === "a") pm = index === 1;
      continue;
    }
    if (key === "u") return undefined;
    let limit = code.length;
    if (limit === 1) limit = key === "z" ? 3 : 2;
    if (code === "yy" && !tokens[i + 1]?.code && !/^\d/.test(tokens[i + 1]?.literal ?? "")) limit = 4;
    const start = p;
    while (p - start < limit && p < text.length && text[p] >= "0" && text[p] <= "9") ++p;
    if (p - start < code.length) return undefined;
    fields[key] = Number(text.slice(start, p));
    if (key === "y" && p - start === 2) {
      const current = new Date().getFullYear();
      fields.y += Math.floor(current / 100) * 100;
      if (fields.y > current + 50) fields.y -= 100;
    }
  }
  const {y, m, d, h, n, s, z} = fields;
  // DWScript tolerates a single unconsumed trailing character.
  if (p + 1 < text.length || (pm !== undefined && h > 12) || !$dtValidTime(h, n, s, z)) return undefined;
  let dt;
  if (y || m || d) {
    dt = $dtEncode(y, m, d, h, n, s, z, zone);
    if (dt === undefined) return undefined;
  } else {
    dt = (((h * 60 + n) * 60 + s) * 1000 + z) / $dtDayMS;
    if ($dtUTC(zone)) dt = $dtLocalDateTimeToUTCDateTime($dtDate() + dt) % 1;
  }
  return pm ? dt + 0.5 : dt;
}

function $dtParseFormats(formats, text, fallback, zone) {
  for (const format of formats) {
    const dt = $dtTryParse(format, text, zone);
    if (dt !== undefined) return dt;
  }
  return fallback;
}

function $dtStrToDateDef(text, fallback, zone) {
  const s = $dtSettings;
  return $dtParseFormats([s.ShortDateFormat, s.LongDateFormat], text, fallback, zone);
}

function $dtStrToTimeDef(text, fallback, zone) {
  const s = $dtSettings;
  return $dtParseFormats([s.ShortTimeFormat, s.LongTimeFormat], text, fallback, zone);
}

function $dtStrToDateTimeDef(text, fallback, zone) {
  const {ShortDateFormat: sd, LongDateFormat: ld, ShortTimeFormat: st, LongTimeFormat: lt} = $dtSettings;
  return $dtParseFormats([sd + " " + st, sd + " " + lt, ld + " " + lt, ld + " " + st, sd, ld], text, fallback, zone);
}

// The upstream JS target returns zero on an unsuccessful StrTo* conversion.
const $dtStrToDate = (text, zone) => $dtStrToDateDef(text, 0, zone);
const $dtStrToTime = (text, zone) => $dtStrToTimeDef(text, 0, zone);
const $dtStrToDateTime = (text, zone) => $dtStrToDateTimeDef(text, 0, zone);
const $dtParseDateTime = (format, text, zone) => $dtTryParse(format, text, zone) ?? 0;

const $dtDateToISO8601 = dt => $dtCivil(dt).toISOString().slice(0, 10);
const $dtDateTimeToRFC822 = dt => $dtCivil(dt).toUTCString();
function $dtDateTimeToISO8601(dt, precision) {
  const d = $dtCivil(dt);
  const length = precision === "msec" ? 23 : precision === "sec" || d.getUTCSeconds() ? 19 : 16;
  return d.toISOString().slice(0, length) + "Z";
}

function $dtISO8601ToDateTime(line, column, text) {
  const parts = /^(\d{4})-(\d\d)-(\d\d)(?:[T ](\d\d):(\d\d)(?::(\d\d)(?:\.(\d+))?)?(Z|[+-]\d\d:?\d\d)?)?$/i.exec(text);
  if (parts) {
    const [, y, m, d, h = "00", n = "00", s = "00", frac = "", zone = "Z"] = parts;
    if ($dtValidDate(+y, +m, +d) && $dtValidTime(+h, +n, +s, 0)) {
      const date = new Date(y + "-" + m + "-" + d + "T" + h + ":" + n + ":" + s +
        "." + frac.slice(0, 3).padEnd(3, "0") + zone);
      if (Number.isFinite(date.getTime())) return $dtValue(date);
    }
  }
  throw new $ScriptError("Invalid ISO8601", line, column, "Exception");
}

function $dtRFC822ToDateTime(text) {
  const d = new Date(text);
  return Number.isFinite(d.getTime()) ? $dtValue(d) : 0;
}
