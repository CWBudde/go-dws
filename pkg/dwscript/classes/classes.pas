unit Classes;

interface

const dupIgnore = 0;
const dupError = 1;
const dupAccept = 2;

type TStringBuilder = class
   constructor Create;
   function Append(value: Variant): TStringBuilder;
   procedure Clear;
   function Length: Integer;
   function ToString: String;
   class operator += Variant uses Append;
end;

type TList = class
private
   FItems: array of TObject;
   procedure CheckIndex(index: Integer);
public
   function Add(obj: TObject): Integer;
   procedure Clear;
   function Count: Integer;
   procedure Delete(index: Integer);
   function GetItems(index: Integer): TObject;
   procedure SetItems(index: Integer; value: TObject);
   function IndexOf(obj: TObject): Integer;
   procedure Insert(index: Integer; obj: TObject);
   function Remove(obj: TObject): Integer;
   function Contains(obj: TObject): Boolean;
   property Items[x: Integer]: TObject read GetItems write SetItems; default;
   class operator += TObject uses Add;
   class operator -= TObject uses Remove;
   class operator in TObject uses Contains;
end;

type TStrings = class
private
   type TEntry = record
      Str: String;
      Obj: TObject;
   end;
   FEntries: array of TEntry;
   procedure CheckIndex(index: Integer);
   procedure CheckUnsorted;
   function Compare(a, b: String): Integer;
   function CompareEntries(a, b: TEntry): Integer;
   function Lines: array of String;
   procedure ReplaceAll(items: array of String);
protected
   FCaseSensitive, FSorted: Boolean;
   FDuplicates: Integer;
   function Search(s: String; var index: Integer): Boolean;
   procedure SortEntries;
public
   function Add(str: String): Integer;
   function AddObject(s: String; aObject: TObject): Integer;
   procedure InsertObject(index: Integer; s: String; aObject: TObject);
   function IndexOfObject(aObject: TObject): Integer;
   function GetObjects(index: Integer): TObject;
   procedure SetObjects(index: Integer; value: TObject);
   property Objects[x: Integer]: TObject read GetObjects write SetObjects;
   procedure Insert(index: Integer; str: String);
   procedure Delete(index: Integer);
   procedure Remove(str: String);
   procedure Exchange(index1, index2: Integer);
   procedure Move(curIndex, newIndex: Integer);
   procedure Clear;
   function IndexOf(str: String): Integer;
   function IndexOfName(str: String): Integer;
   function Contains(str: String): Boolean;
   function Get(index: Integer): String;
   function GetCount: Integer;
   function GetStrings(index: Integer): String;
   procedure SetStrings(index: Integer; value: String);
   function GetText: String;
   procedure SetText(value: String);
   function GetCommaText: String;
   procedure SetCommaText(value: String);
   function GetNames(index: Integer): String;
   function GetValues(str: String): String;
   procedure SetValues(str, value: String);
   function GetValueFromIndex(index: Integer): String;
   procedure SetValueFromIndex(index: Integer; value: String);
   property Count: Integer read GetCount;
   property Strings[x: Integer]: String read GetStrings write SetStrings; default;
   property Text: String read GetText write SetText;
   property CommaText: String read GetCommaText write SetCommaText;
   property Names[x: Integer]: String read GetNames;
   property Values[s: String]: String read GetValues write SetValues;
   property ValueFromIndex[x: Integer]: String read GetValueFromIndex write SetValueFromIndex;
   class operator += String uses Add;
   class operator -= String uses Remove;
   class operator in String uses Contains;
end;

type TStringList = class(TStrings)
   procedure Sort;
   function Find(s: String; var index: Integer): Boolean;
   procedure SetCaseSensitive(value: Boolean);
   procedure SetSorted(value: Boolean);
   property CaseSensitive: Boolean read FCaseSensitive write SetCaseSensitive;
   property Sorted: Boolean read FSorted write SetSorted;
   property Duplicates: Integer read FDuplicates write FDuplicates;
end;

implementation

procedure InitBuilder(b: TStringBuilder); external;
procedure WriteBuilder(b: TStringBuilder; s: String); external;
function ReadBuilder(b: TStringBuilder): String; external;
function BuilderSize(b: TStringBuilder): Integer; external;
procedure ResetBuilder(b: TStringBuilder); external;
function ParseLines(s: String): array of String; external;
function ParseComma(s: String): array of String; external;
function FormatComma(items: array of String): String; external;

constructor TStringBuilder.Create;
begin
   InitBuilder(Self);
end;

function TStringBuilder.Append(value: Variant): TStringBuilder;
begin
   WriteBuilder(Self, VarToStr(value));
   Result := Self;
end;

procedure TStringBuilder.Clear;
begin
   ResetBuilder(Self);
end;

function TStringBuilder.Length: Integer;
begin
   Result := BuilderSize(Self);
end;

function TStringBuilder.ToString: String;
begin
   Result := ReadBuilder(Self);
end;

procedure CheckListIndex(index, size: Integer);
begin
   if (index < 0) or (index >= size) then
      raise Exception.Create('List index out of bounds (' + IntToStr(index) + ')');
end;

procedure TList.CheckIndex(index: Integer);
begin
   CheckListIndex(index, FItems.Length);
end;

function TList.Add(obj: TObject): Integer;
begin
   Result := FItems.Length;
   FItems.Add(obj);
end;

procedure TList.Clear;
begin
   FItems.SetLength(0);
end;

function TList.Count: Integer;
begin
   Result := FItems.Length;
end;

procedure TList.Delete(index: Integer);
begin
   CheckIndex(index);
   FItems.Delete(index);
end;

function TList.GetItems(index: Integer): TObject;
begin
   CheckIndex(index);
   Result := FItems[index];
end;

procedure TList.SetItems(index: Integer; value: TObject);
begin
   CheckIndex(index);
   FItems[index] := value;
end;

function TList.IndexOf(obj: TObject): Integer;
begin
   Result := FItems.IndexOf(obj);
end;

procedure TList.Insert(index: Integer; obj: TObject);
begin
   if index <> FItems.Length then CheckIndex(index);
   FItems.Insert(index, obj);
end;

function TList.Remove(obj: TObject): Integer;
begin
   Result := Self.IndexOf(obj);
   if Result >= 0 then Self.Delete(Result);
end;

function TList.Contains(obj: TObject): Boolean;
begin
   Result := Self.IndexOf(obj) >= 0;
end;

procedure TStrings.CheckIndex(index: Integer);
begin
   CheckListIndex(index, FEntries.Length);
end;

procedure TStrings.CheckUnsorted;
begin
   if FSorted then
      raise Exception.Create('List operation not allowed when sorted');
end;

function TStrings.Compare(a, b: String): Integer;
begin
   if FCaseSensitive then
      Result := CompareStr(a, b)
   else Result := CompareText(a, b);
end;

function TStrings.CompareEntries(a, b: TEntry): Integer;
begin
   Result := Compare(a.Str, b.Str);
end;

procedure TStrings.SortEntries;
begin
   FEntries.Sort(@CompareEntries);
end;

function TStrings.Search(s: String; var index: Integer): Boolean;
begin
   var lo := 0;
   var hi := FEntries.Length;
   while lo < hi do begin
      var mid := (lo + hi) div 2;
      if Compare(FEntries[mid].Str, s) < 0 then
         lo := mid + 1
      else hi := mid;
   end;
   index := lo;
   if lo < FEntries.Length then
      Result := Compare(FEntries[lo].Str, s) = 0;
end;

function TStrings.Add(str: String): Integer;
begin
   Result := AddObject(str, nil);
end;

function TStrings.AddObject(s: String; aObject: TObject): Integer;
begin
   var item: TEntry;
   item.Str := s;
   item.Obj := aObject;
   Result := FEntries.Length;
   if FSorted then
      if Search(s, Result) then begin
         if FDuplicates = dupIgnore then Exit;
         if FDuplicates = dupError then
            raise Exception.Create('List does not allow duplicates');
      end;
   FEntries.Insert(Result, item);
end;

procedure TStrings.Insert(index: Integer; str: String);
begin
   InsertObject(index, str, nil);
end;

procedure TStrings.InsertObject(index: Integer; s: String; aObject: TObject);
begin
   CheckUnsorted;
   if index <> FEntries.Length then CheckIndex(index);
   var item: TEntry;
   item.Str := s;
   item.Obj := aObject;
   FEntries.Insert(index, item);
end;

function TStrings.IndexOfObject(aObject: TObject): Integer;
begin
   for var i := 0 to FEntries.High do
      if FEntries[i].Obj = aObject then Exit(i);
   Result := -1;
end;

function TStrings.GetObjects(index: Integer): TObject;
begin
   CheckIndex(index);
   Result := FEntries[index].Obj;
end;

procedure TStrings.SetObjects(index: Integer; value: TObject);
begin
   CheckIndex(index);
   FEntries[index].Obj := value;
end;

procedure TStrings.Delete(index: Integer);
begin
   CheckIndex(index);
   FEntries.Delete(index);
end;

procedure TStrings.Clear;
begin
   FEntries.SetLength(0);
end;

procedure TStrings.Exchange(index1, index2: Integer);
begin
   CheckIndex(index1);
   CheckIndex(index2);
   FEntries.Swap(index1, index2);
end;

procedure TStrings.Move(curIndex, newIndex: Integer);
begin
   CheckUnsorted;
   CheckIndex(curIndex);
   CheckIndex(newIndex);
   FEntries.Move(curIndex, newIndex);
end;

procedure TStrings.Remove(str: String);
begin
   var i := Self.IndexOf(str);
   if i >= 0 then Self.Delete(i);
end;

function TStrings.IndexOf(str: String): Integer;
begin
   if FSorted then begin
      if Search(str, Result) then Exit;
   end else
      for var i := 0 to FEntries.High do
         if Compare(FEntries[i].Str, str) = 0 then Exit(i);
   Result := -1;
end;

function TStrings.Contains(str: String): Boolean;
begin
   Result := Self.IndexOf(str) >= 0;
end;

function TStrings.Get(index: Integer): String;
begin
   CheckIndex(index);
   Result := FEntries[index].Str;
end;

function TStrings.GetCount: Integer;
begin
   Result := FEntries.Length;
end;

function TStrings.GetStrings(index: Integer): String;
begin
   Result := Get(index);
end;

procedure TStrings.SetStrings(index: Integer; value: String);
begin
   CheckUnsorted;
   CheckIndex(index);
   FEntries[index].Str := value;
end;

function TStrings.Lines: array of String;
begin
   for var i := 0 to FEntries.High do
      Result.Add(FEntries[i].Str);
end;

procedure TStrings.ReplaceAll(items: array of String);
begin
   Clear;
   for var s in items do Self.Add(s);
end;

function TStrings.GetText: String;
begin
   if FEntries.Length > 0 then
      Result := Lines.Join(#13#10) + #13#10;
end;

procedure TStrings.SetText(value: String);
begin
   ReplaceAll(ParseLines(value));
end;

function TStrings.GetCommaText: String;
begin
   Result := FormatComma(Lines);
end;

procedure TStrings.SetCommaText(value: String);
begin
   ReplaceAll(ParseComma(value));
end;

function TStrings.GetNames(index: Integer): String;
begin
   var s := Get(index);
   var p := Pos('=', s);
   if p > 0 then Result := Copy(s, 1, p-1);
end;

function TStrings.IndexOfName(str: String): Integer;
begin
   for var i := 0 to FEntries.High do
      if Pos('=', FEntries[i].Str) > 0 then
         if Compare(GetNames(i), str) = 0 then Exit(i);
   Result := -1;
end;

function TStrings.GetValues(str: String): String;
begin
   var i := IndexOfName(str);
   if i >= 0 then Result := GetValueFromIndex(i);
end;

procedure TStrings.SetValues(str, value: String);
begin
   var i := IndexOfName(str);
   if value = '' then begin
      if i >= 0 then Self.Delete(i);
   end else begin
      CheckUnsorted;
      var s := str + '=' + value;
      if i >= 0 then SetStrings(i, s) else Self.Add(s);
   end;
end;

function TStrings.GetValueFromIndex(index: Integer): String;
begin
   var s := Get(index);
   Result := Copy(s, Pos('=', s)+1, Length(s));
end;

procedure TStrings.SetValueFromIndex(index: Integer; value: String);
begin
   var s := Get(index);
   SetStrings(index, Copy(s, 1, Pos('=', s)) + value);
end;

procedure TStringList.Sort;
begin
   if not FSorted then SortEntries;
end;

function TStringList.Find(s: String; var index: Integer): Boolean;
begin
   Result := Search(s, index);
end;

procedure TStringList.SetCaseSensitive(value: Boolean);
begin
   if FCaseSensitive = value then Exit;
   FCaseSensitive := value;
   if FSorted then SortEntries;
end;

procedure TStringList.SetSorted(value: Boolean);
begin
   if value and not FSorted then SortEntries;
   FSorted := value;
end;

end.
