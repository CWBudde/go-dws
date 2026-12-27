package js

import "testing"

func TestMapGrowthAndDeletion(t *testing.T) {
	runScalarChecks(t, collectionsJS+objectJS+`
    // xxHash32 seed 0 of "abcdefghijklmnop" encoded as UTF-16LE units.
    check($stringHash(String.fromCharCode(0x6261, 0x6463, 0x6665, 0x6867, 0x6a69, 0x6c6b, 0x6e6d, 0x706f)) >>> 0, 0x9d2d8b62);
    check($mapHash("a") >>> 0, 3664126901);
    check($mapHash(10n) >>> 0, 2295946489);
    const table = new $Assoc();
    const slot = i => $mapSlot(table, "long key 🎵" + i, () => 0n, 4, 9);
    const first = slot(0);
    for (let i = 0; i < 160; i++) slot(i).value = BigInt(i + 1);
    check(first.value, 1n);
    for (let i = 0; i < 160; i += 3) check(table.delete("long key 🎵" + i), true);
    for (let i = 0; i < 160; i++) check(slot(i).value, i % 3 ? BigInt(i + 1) : 0n);
    check(table.keys().length, 106);
    first.value = 42n;
    check(slot(0).value, 42n);
    table.clear();
    check(first.value, 0n);
    check(table.length, 0);
    fault(() => { $mapSlot(null, 0n, () => 0n, 4, 9).value = 1n; }, "Cannot write to nil associative array");
`)
}

func TestSetMasks(t *testing.T) {
	runScalarChecks(t, collectionsJS+objectJS+`
    for (let i = 0n; i < 16n; i++) {
      const a = $setFromInt(i);
      for (let j = 0n; j < 16n; j++) {
        const b = $setFromInt(j);
        check($setMask($setCombine(a, b, "set.add")), i | j);
        check($setMask($setCombine(a, b, "set.sub")), i & ~j);
        check($setMask($setCombine(a, b, "set.mul")), i & j);
        check($setSubset(a, b, true), (j & ~i) === 0n);
      }
    }
    const twoWords = $setRange(30n, 34n);
    check($setWords(twoWords, 4, 9).join(","), "-1073741824,7");
    const large = $setRange(0n, 9223372036854775807n);
    fault(() => $setWords(large, 4, 9), "Array length too large");
    fault(() => $setItems(large, false, 4, 9), "Array length too large");
`)
}
