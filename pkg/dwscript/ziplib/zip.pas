unit System.Zip;

interface

type TDeflateCompressor = class
   constructor Create(compression: Integer = 7);
   procedure WriteData(data: String);
   function Flush: String;
   function CRC32: Integer;
   function SizeIn: Integer;
   function SizeOut: Integer;
end;

type TZipWriter = class
   constructor CreateInMemory;
   procedure AddData(data: String; compression: Integer; nameInZip: String);
   function CloseInMemory: String;
   procedure Close;
end;

type TZipReader = class
   constructor FromData(data: String);
   function Count: Integer;
   function IndexOf(name: String): Integer;
   function GetName(index: Integer): String;
   function GetFullSize(index: Integer): Integer;
   function GetZipSize(index: Integer): Integer;
   function GetData(index: Integer): String;
   procedure Close;
   property Names[i: Integer]: String read GetName;
   property FullSize[i: Integer]: Integer read GetFullSize;
   property ZipSize[i: Integer]: Integer read GetZipSize;
   property Data[i: Integer]: String read GetData;
end;

implementation

procedure StartDeflate(c: TDeflateCompressor; level: Integer); external;
procedure WriteDeflate(c: TDeflateCompressor; data: String); external;
function FlushDeflate(c: TDeflateCompressor): String; external;
function DeflateCRC(c: TDeflateCompressor): Integer; external;
function DeflateSizeIn(c: TDeflateCompressor): Integer; external;
function DeflateSizeOut(c: TDeflateCompressor): Integer; external;

constructor TDeflateCompressor.Create(compression: Integer);
begin
   StartDeflate(Self, compression);
end;

procedure TDeflateCompressor.WriteData(data: String);
begin
   WriteDeflate(Self, data);
end;

function TDeflateCompressor.Flush: String;
begin
   Result := FlushDeflate(Self);
end;

function TDeflateCompressor.CRC32: Integer;
begin
   Result := DeflateCRC(Self);
end;

function TDeflateCompressor.SizeIn: Integer;
begin
   Result := DeflateSizeIn(Self);
end;

function TDeflateCompressor.SizeOut: Integer;
begin
   Result := DeflateSizeOut(Self);
end;

procedure StartZip(w: TZipWriter); external;
procedure AddZipData(w: TZipWriter; data: String; level: Integer; name: String); external;
function FinishZip(w: TZipWriter): String; external;

constructor TZipWriter.CreateInMemory;
begin
   StartZip(Self);
end;

procedure TZipWriter.AddData(data: String; compression: Integer; nameInZip: String);
begin
   AddZipData(Self, data, compression, nameInZip);
end;

function TZipWriter.CloseInMemory: String;
begin
   Result := FinishZip(Self);
end;

procedure TZipWriter.Close;
begin
   FinishZip(Self);
end;

procedure OpenZip(r: TZipReader; data: String); external;
function ZipCount(r: TZipReader): Integer; external;
function ZipIndex(r: TZipReader; name: String): Integer; external;
function ZipName(r: TZipReader; i: Integer): String; external;
function ZipFullSize(r: TZipReader; i: Integer): Integer; external;
function ZipPackedSize(r: TZipReader; i: Integer): Integer; external;
function ZipData(r: TZipReader; i: Integer): String; external;
procedure CloseZip(r: TZipReader); external;

constructor TZipReader.FromData(data: String);
begin
   OpenZip(Self, data);
end;

function TZipReader.Count: Integer;
begin
   Result := ZipCount(Self);
end;

function TZipReader.IndexOf(name: String): Integer;
begin
   Result := ZipIndex(Self, name);
end;

function TZipReader.GetName(index: Integer): String;
begin
   Result := ZipName(Self, index);
end;

function TZipReader.GetFullSize(index: Integer): Integer;
begin
   Result := ZipFullSize(Self, index);
end;

function TZipReader.GetZipSize(index: Integer): Integer;
begin
   Result := ZipPackedSize(Self, index);
end;

function TZipReader.GetData(index: Integer): String;
begin
   Result := ZipData(Self, index);
end;

procedure TZipReader.Close;
begin
   CloseZip(Self);
end;

end.
