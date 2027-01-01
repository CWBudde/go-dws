unit System.MathComplex;

type TComplex = record
   Re, Im: Float;
end;

function Complex(real, imaginary: Float): TComplex;
begin
   Result.Re := real;
   Result.Im := imaginary;
end;

function ComplexToStr(const c: TComplex): String;
begin
   Result := c.Re.ToString(2);
   if c.Im > 0 then
      Result += ' + ' + c.Im.ToString(2) + 'i'
   else if c.Im < 0 then
      Result += ' - ' + (-c.Im).ToString(2) + 'i';
end;

function ComplexReal(const c: TComplex): Float;
begin
   Result := c.Re;
end;

function ComplexImag(const c: TComplex): Float;
begin
   Result := c.Im;
end;

function Abs(v: TComplex): Float; overload;
begin
   Result := Sqrt(Sqr(v.Re) + Sqr(v.Im));
end;

function ComplexNeg(const v: TComplex): TComplex;
begin
   Result := Complex(-v.Re, -v.Im);
end;

function ComplexConjugate(const v: TComplex): TComplex;
begin
   Result := Complex(v.Re, -v.Im);
end;

function ComplexAdd(const a, b: TComplex): TComplex;
begin
   Result := Complex(a.Re + b.Re, a.Im + b.Im);
end;

function ComplexSub(const a, b: TComplex): TComplex;
begin
   Result := Complex(a.Re - b.Re, a.Im - b.Im);
end;

function ComplexMult(const a, b: TComplex): TComplex;
begin
   Result := Complex(a.Re * b.Re - a.Im * b.Im, a.Im * b.Re + a.Re * b.Im);
end;

function ComplexDiv(const a, b: TComplex): TComplex;
begin
   var d := Sqr(b.Re) + Sqr(b.Im);
   Result := Complex((a.Re * b.Re + a.Im * b.Im) / d, (a.Im * b.Re - a.Re * b.Im) / d);
end;

function ComplexExp(const v: TComplex): TComplex;
begin
   // DWScript stores the sine output of SinCos in the first component.
   var f := Exp(v.Re);
   Result := Complex(f * Sin(v.Im), f * Cos(v.Im));
end;

operator + (TComplex, TComplex): TComplex uses ComplexAdd;
operator - (TComplex, TComplex): TComplex uses ComplexSub;
operator * (TComplex, TComplex): TComplex uses ComplexMult;
operator / (TComplex, TComplex): TComplex uses ComplexDiv;

type TComplexHelper = helper for TComplex
   function ToString: String; begin Result := ComplexToStr(Self); end;
   function Real: Float; begin Result := ComplexReal(Self); end;
   function Imag: Float; begin Result := ComplexImag(Self); end;
   function Negate: TComplex; begin Result := ComplexNeg(Self); end;
   function Conjugate: TComplex; begin Result := ComplexConjugate(Self); end;
   function Add(const b: TComplex): TComplex; begin Result := ComplexAdd(Self, b); end;
   function Sub(const b: TComplex): TComplex; begin Result := ComplexSub(Self, b); end;
   function Mult(const b: TComplex): TComplex; begin Result := ComplexMult(Self, b); end;
   function &Div(const b: TComplex): TComplex; begin Result := ComplexDiv(Self, b); end;
   function Exp: TComplex; begin Result := ComplexExp(Self); end;
end;

end.
