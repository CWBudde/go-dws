unit System.Data.TimeSeries;

interface

type TimeSeriesExtractionOption = (tseoIgnoreNulls);
type TimeSeriesExtractionOptions = set of TimeSeriesExtractionOption;

type TimeSeries = class
   constructor Create;
   function AddSequence(name: String; decimals: Integer): Integer;
   function SequenceCount: Integer;
   procedure Optimize;
   procedure StoreSample(sequenceName: String; timestamp: Integer; value: Float);
   function GetSample(sequenceName: String; timestamp: Integer): Float;
   function NextTimeStamp(var timestamp: Integer): Boolean;
   function ExtractSamples(sequenceName: String; fromTimestamp, toTimestamp: Integer;
      timestamps: array of Integer; values: array of Float; options: TimeSeriesExtractionOptions): Integer;
end;

implementation

procedure InitSeries(ts: TimeSeries); external;
function AddSeries(ts: TimeSeries; name: String; decimals: Integer): Integer; external;
function CountSeries(ts: TimeSeries): Integer; external;
procedure PackSeries(ts: TimeSeries); external;
procedure WriteSample(ts: TimeSeries; name: String; stamp: Integer; value: Float); external;
function ReadSample(ts: TimeSeries; name: String; stamp: Integer): Float; external;
function NextStamp(ts: TimeSeries; var stamp: Integer): Boolean; external;
procedure ReadSamples(ts: TimeSeries; name: String; first, last: Integer; ignoreNulls: Boolean;
   var stamps: array of Integer; var samples: array of Float); external;

constructor TimeSeries.Create;
begin
   InitSeries(Self);
end;

function TimeSeries.AddSequence(name: String; decimals: Integer): Integer;
begin
   Result := AddSeries(Self, name, decimals);
end;

function TimeSeries.SequenceCount: Integer;
begin
   Result := CountSeries(Self);
end;

procedure TimeSeries.Optimize;
begin
   PackSeries(Self);
end;

procedure TimeSeries.StoreSample(sequenceName: String; timestamp: Integer; value: Float);
begin
   WriteSample(Self, sequenceName, timestamp, value);
end;

function TimeSeries.GetSample(sequenceName: String; timestamp: Integer): Float;
begin
   Result := ReadSample(Self, sequenceName, timestamp);
end;

function TimeSeries.NextTimeStamp(var timestamp: Integer): Boolean;
begin
   Result := NextStamp(Self, timestamp);
end;

function TimeSeries.ExtractSamples(sequenceName: String; fromTimestamp, toTimestamp: Integer;
   timestamps: array of Integer; values: array of Float; options: TimeSeriesExtractionOptions): Integer;
begin
   // Only the new range crosses the host boundary. Add preserves the
   // caller's arrays, including any aliases and existing elements.
   var stamps: array of Integer;
   var samples: array of Float;
   ReadSamples(Self, sequenceName, fromTimestamp, toTimestamp, tseoIgnoreNulls in options, stamps, samples);
   timestamps.Add(stamps);
   values.Add(samples);
   Result := stamps.Length;
end;

end.
