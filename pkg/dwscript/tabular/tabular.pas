unit System.Data.Tabular;

interface

type TabularData = class
   constructor Create;
   procedure AddColumn(name: String; values: array of Float);
   function DropColumn(columnName: String): Boolean;
   function EvaluateNewColumn(columnName: String; opcodes: array of String): Float;
   function EvaluateAggregate(aggregateFunc: String; opcodes: array of String): Float;
end;

implementation

procedure InitTable(tab: TabularData); external;
procedure AddTableColumn(tab: TabularData; name: String; values: array of Float); external;
function DropTableColumn(tab: TabularData; name: String): Boolean; external;
procedure ComputeTableColumn(tab: TabularData; name: String; codes: array of String); external;
function AggregateTable(tab: TabularData; name: String; codes: array of String): Float; external;

constructor TabularData.Create;
begin
   InitTable(Self);
end;

procedure TabularData.AddColumn(name: String; values: array of Float);
begin
   AddTableColumn(Self, name, values);
end;

function TabularData.DropColumn(columnName: String): Boolean;
begin
   Result := DropTableColumn(Self, columnName);
end;

function TabularData.EvaluateNewColumn(columnName: String; opcodes: array of String): Float;
begin
   ComputeTableColumn(Self, columnName, opcodes);
   // The upstream function leaves its Float result at the default.
   Result := 0;
end;

function TabularData.EvaluateAggregate(aggregateFunc: String; opcodes: array of String): Float;
begin
   Result := AggregateTable(Self, aggregateFunc, opcodes);
end;

end.
