unit System.BigIntegers;

// The host provides the opaque BigInteger type and its value operations.
function BigIntegerToString(v: BigInteger; base: Integer = 10): String; external;
function StringToBigInteger(s: String; base: Integer = 10): BigInteger; external;
function BigIntegerToHex(v: BigInteger): String; external;
function HexToBigInteger(h: String): BigInteger; external;

function BigIntegerBitLength(v: BigInteger): Integer; external;
function BigIntegerPopCount(v: BigInteger): Integer; external;
function BigIntegerTestBit(v: BigInteger; bit: Integer): Boolean; external;
function BigIntegerWithBit(v: BigInteger; bit: Integer; value: Boolean): BigInteger; external;
function BigIntegerToBlobParameter(v: BigInteger): Variant; external;
function BlobFieldToBigInteger(b: String): BigInteger; external;

procedure BigIntegerSetBit(var v: BigInteger; bit: Integer; value: Boolean = True); helper SetBit;
begin
   v := BigIntegerWithBit(v, bit, value);
end;

procedure BigIntegerClearBit(var v: BigInteger; bit: Integer); helper ClearBit;
begin
   v := BigIntegerWithBit(v, bit, False);
end;

type TBigIntegerHelper = helper for BigInteger
   function ToString(base: Integer = 10): String; begin Result := BigIntegerToString(Self, base); end;
   function ToHex: String; begin Result := BigIntegerToHex(Self); end;
   function ToInteger: Integer; begin Result := Integer(Self); end;
   function ToFloat: Float; begin Result := Float(Self); end;
   function BitLength: Integer; begin Result := BigIntegerBitLength(Self); end;
   function PopCount: Integer; begin Result := BigIntegerPopCount(Self); end;
   function TestBit(bit: Integer): Boolean; begin Result := BigIntegerTestBit(Self, bit); end;
   function ToBlobParameter: Variant; begin Result := BigIntegerToBlobParameter(Self); end;
end;

type TBigIntegerStringHelper = helper for String
   function ToBigInteger(base: Integer = 10): BigInteger; begin Result := StringToBigInteger(Self, base); end;
   function HexToBigInteger: BigInteger; begin Result := StringToBigInteger(Self, 16); end;
end;

end.
