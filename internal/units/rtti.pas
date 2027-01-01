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

function TypeOf(aClass: TClass): TRTTITypeInfo; overload; external;
function RTTIRawAttributes: TRTTIRawAttributes;

implementation

function TRTTITypeInfo.Name: String;
begin
   if FID <> 0 then Result := FName;
end;

function BuildAttributes: TRTTIRawAttributes; external;
function SymbolName(attr: TCustomAttribute): String; external;
function SymbolType(attr: TCustomAttribute): TRTTITypeInfo; external;
function PropertyCapabilities(attr: RTTIPropertyAttribute): Integer; external;
function ReadProperty(attr: RTTIPropertyAttribute; handle: Variant): Variant; external;
function WriteProperty(attr: RTTIPropertyAttribute; handle, value: Variant): String; external;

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
var Ready, Building: Boolean;

// Keep one set of instances in private unit storage until finalization.
// A failed build never publishes a partially initialized array.
function RTTIRawAttributes: TRTTIRawAttributes;
begin
   if not Ready then begin
      if Building then
         raise Exception.Create('Recursive attribute construction');
      Building := True;
      try
         Cached := BuildAttributes;
         Ready := True;
      finally
         Building := False;
      end;
   end;
   Result := Cached.Copy;
end;

end.
