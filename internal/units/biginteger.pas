unit System.BigIntegers;

// The host provides the opaque BigInteger type and its value operations.
function BigIntegerToString(v: BigInteger; base: Integer = 10): String; external;
function StringToBigInteger(s: String; base: Integer = 10): BigInteger; external;
function BigIntegerToHex(v: BigInteger): String; external;
function HexToBigInteger(h: String): BigInteger; external;

type TBigIntegerHelper = helper for BigInteger
   function ToString(base: Integer = 10): String; begin Result := BigIntegerToString(Self, base); end;
   function ToHex: String; begin Result := BigIntegerToHex(Self); end;
   function ToInteger: Integer; begin Result := Integer(Self); end;
   function ToFloat: Float; begin Result := Float(Self); end;
end;

type TBigIntegerStringHelper = helper for String
   function ToBigInteger(base: Integer = 10): BigInteger; begin Result := StringToBigInteger(Self, base); end;
   function HexToBigInteger: BigInteger; begin Result := StringToBigInteger(Self, 16); end;
end;

end.
