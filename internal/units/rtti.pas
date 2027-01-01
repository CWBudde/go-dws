unit System.RTTI;

interface

type
   TRTTITypeInfo = record
      private
         FID: Integer;
         FName: String;
      public
         function Name: String;
   end;

   TRTTIRawAttribute = record
      private
         FType: TRTTITypeInfo;
         FAttribute: TCustomAttribute;
      public
         property T: TRTTITypeInfo read FType;
         property A: TCustomAttribute read FAttribute;
   end;

   TRTTIRawAttributes = array of TRTTIRawAttribute;

   RTTIPropertyAttribute = class(TCustomAttribute)
      public
         const capReadable = 1;
         const capWriteable = 2;
         function Name: String;
         function Typ: TRTTITypeInfo;
         function Capabilities: Integer;
         function Getter(handle: Variant): Variant;
         function Setter(handle, value: Variant): String;
   end;

   RTTIMethodAttribute = class(TCustomAttribute)
      public
         const infoOverlap = 1;
         const infoOverride = 2;
         const infoStatic = 4;
         const infoClass = 8;
         const infoOverload = 16;
         const infoAbstract = 32;
         const infoFinal = 64;
         function Name: String;
         function Typ: TRTTITypeInfo;
         function Info: Integer;
         function VMTIndex: Integer;
         function Call(instance: Variant; const args: array of const): Variant;
   end;

function TypeOf(aClass: TClass): TRTTITypeInfo; overload; external;
function RTTIRawAttributes: TRTTIRawAttributes;

implementation

function TRTTITypeInfo.Name: String;
begin
   if FID <> 0 then Result := FName;
end;

function AttributesPending: Boolean; external;
function BuildAttributes: TRTTIRawAttributes; external;
function SymbolName(attr: TCustomAttribute): String; external;
function SymbolType(attr: TCustomAttribute): TRTTITypeInfo; external;
function PropertyCapabilities(attr: RTTIPropertyAttribute): Integer; external;
function ReadProperty(attr: RTTIPropertyAttribute; handle: Variant): Variant; external;
function WriteProperty(attr: RTTIPropertyAttribute; handle, value: Variant): String; external;

function MethodInfo(attr: RTTIMethodAttribute): Integer; external;
function MethodSlot(attr: RTTIMethodAttribute): Integer; external;
function InvokeMethod(attr: RTTIMethodAttribute; instance: Variant; const args: array of const): Variant; external;

function RTTIMethodAttribute.Name: String;
begin
   Result := SymbolName(Self);
end;

function RTTIMethodAttribute.Typ: TRTTITypeInfo;
begin
   Result := SymbolType(Self);
end;

function RTTIMethodAttribute.Info: Integer;
begin
   Result := MethodInfo(Self);
end;

function RTTIMethodAttribute.VMTIndex: Integer;
begin
   Result := MethodSlot(Self);
end;

function RTTIMethodAttribute.Call(instance: Variant; const args: array of const): Variant;
begin
   Result := InvokeMethod(Self, instance, args);
end;

function RTTIPropertyAttribute.Name: String;
begin
   Result := SymbolName(Self);
end;

function RTTIPropertyAttribute.Typ: TRTTITypeInfo;
begin
   Result := SymbolType(Self);
end;

function RTTIPropertyAttribute.Capabilities: Integer;
begin
   Result := PropertyCapabilities(Self);
end;

function RTTIPropertyAttribute.Getter(handle: Variant): Variant;
begin
   Result := ReadProperty(Self, handle);
end;

function RTTIPropertyAttribute.Setter(handle, value: Variant): String;
begin
   Result := WriteProperty(Self, handle, value);
end;

var Cached: TRTTIRawAttributes;
var Building: Boolean;

// Keep one set of instances in private unit storage until finalization.
// Unit initialization and interleaved declarations can add classes after
// an earlier read. A failed extension leaves the previous array intact.
function RTTIRawAttributes: TRTTIRawAttributes;
begin
   if AttributesPending() then begin
      if Building then
         raise Exception.Create('Recursive attribute construction');
      Building := True;
      try
         Cached := BuildAttributes;
      finally
         Building := False;
      end;
   end;
   Result := Cached.Copy;
end;

end.
