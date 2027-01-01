unit System.IniFiles;

interface

type TIniFile = class
   constructor CreateInMemory(content: String);
   function ReadSections: array of String;
   function ReadSectionNames(section: String): array of String;
   function ReadString(section, name: String; fallback: String = ''): String;
   procedure WriteString(section, name, value: String);
   procedure DeleteKey(section, name: String);
   procedure EraseSection(section: String);
   function ToString: String;
end;

implementation

procedure InitIni(f: TIniFile; content: String); external;
function IniSections(f: TIniFile): array of String; external;
function IniKeys(f: TIniFile; section: String): array of String; external;
function IniRead(f: TIniFile; section, name, fallback: String): String; external;
procedure IniWrite(f: TIniFile; section, name, value: String); external;
procedure IniDelete(f: TIniFile; section, name: String); external;
procedure IniErase(f: TIniFile; section: String); external;
function IniText(f: TIniFile): String; external;

constructor TIniFile.CreateInMemory(content: String);
begin
   InitIni(Self, content);
end;

function TIniFile.ReadSections: array of String;
begin
   Result := IniSections(Self);
end;

function TIniFile.ReadSectionNames(section: String): array of String;
begin
   Result := IniKeys(Self, section);
end;

function TIniFile.ReadString(section, name, fallback: String): String;
begin
   Result := IniRead(Self, section, name, fallback);
end;

procedure TIniFile.WriteString(section, name, value: String);
begin
   IniWrite(Self, section, name, value);
end;

procedure TIniFile.DeleteKey(section, name: String);
begin
   IniDelete(Self, section, name);
end;

procedure TIniFile.EraseSection(section: String);
begin
   IniErase(Self, section);
end;

function TIniFile.ToString: String;
begin
   Result := IniText(Self);
end;

end.
