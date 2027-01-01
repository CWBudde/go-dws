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

function TypeOf(aClass: TClass): TRTTITypeInfo; overload; external;
function RTTIRawAttributes: TRTTIRawAttributes;

implementation

function TRTTITypeInfo.Name: String;
begin
   if FID <> 0 then Result := FName;
end;

function BuildAttributes: TRTTIRawAttributes; external;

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
