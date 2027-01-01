unit System.Math3D;

type TVector = record
   X, Y, Z, W: Float;
end;

function Vector(x, y, z: Float; w: Float = 0): TVector;
begin
   Result.X := x;
   Result.Y := y;
   Result.Z := z;
   Result.W := w;
end;

function VectorToStr(c: TVector): String;
begin
   Result := '[' + c.X.ToString(2) + ' ' + c.Y.ToString(2) + ' ' +
             c.Z.ToString(2) + ' ' + c.W.ToString(2) + ']';
end;

function VectorAdd(a, b: TVector): TVector;
begin
   Result := Vector(a.X + b.X, a.Y + b.Y, a.Z + b.Z, a.W + b.W);
end;

function VectorSub(a, b: TVector): TVector;
begin
   Result := Vector(a.X - b.X, a.Y - b.Y, a.Z - b.Z, a.W - b.W);
end;

function VectorScale(v: TVector; f: Float): TVector; overload;
begin
   Result := Vector(v.X * f, v.Y * f, v.Z * f, v.W * f);
end;

function VectorScale(f: Float; v: TVector): TVector; overload;
begin
   Result := VectorScale(v, f);
end;

// W participates in scaling but is not a spatial component.
function VectorDotProduct(a, b: TVector): Float;
begin
   Result := a.X * b.X + a.Y * b.Y + a.Z * b.Z;
end;

function VectorNormalize(v: TVector): TVector;
begin
   var n := VectorDotProduct(v, v);
   var f: Float;
   if n > 0 then f := 1 / Sqrt(n);
   Result := Vector(v.X * f, v.Y * f, v.Z * f);
end;

operator + (TVector, TVector): TVector uses VectorAdd;
operator - (TVector, TVector): TVector uses VectorSub;
operator * (TVector, Float): TVector uses VectorScale;
operator * (Float, TVector): TVector uses VectorScale;
operator * (TVector, TVector): Float uses VectorDotProduct;

end.
