# DWScript Interfaces: Implementation and Usage Guide

**Document Version:** 1.1
**Date:** September 2026
**Related Tasks:** 7.155, E5, E12

## Overview

This guide provides comprehensive documentation on DWScript's interface system as implemented in go-dws, including interface declarations, class implementation, casting operations, external interfaces for FFI, and practical usage examples.

---

## Table of Contents

1. [Interface Basics](#interface-basics)
2. [Interface Declaration](#interface-declaration)
3. [Interface Inheritance](#interface-inheritance)
4. [Class Implementation](#class-implementation)
5. [Interface Casting](#interface-casting)
6. [Method Dispatch](#method-dispatch)
7. [External Interfaces](#external-interfaces)
8. [Advanced Features](#advanced-features)
9. [Best Practices](#best-practices)
10. [Complete Examples](#complete-examples)

---

## Interface Basics

### What are Interfaces?

Interfaces in DWScript define contracts that classes can implement. An interface specifies a set of methods that implementing classes must provide, enabling polymorphism and flexible API design.

**Key Characteristics:**
- Define method signatures only (no implementation)
- Cannot contain fields; properties use accessor methods
- Support single inheritance
- Classes can implement multiple interfaces
- Type-safe casting via `as` operator
- Runtime method dispatch through interface references

### Why Use Interfaces?

1. **Polymorphism:** Write code that works with any class implementing an interface
2. **Loose Coupling:** Depend on interfaces, not concrete implementations
3. **Multiple "Inheritance":** Classes can implement multiple interfaces
4. **API Design:** Define clean contracts for components
5. **Testing:** Easy to mock implementations

---

## Interface Declaration

### Basic Syntax

```pascal
type
  IMyInterface = interface
    procedure DoSomething;
    function GetValue: Integer;
    procedure SetValue(val: Integer);
  end;
```

**Rules:**
- Interface names conventionally start with `I` (e.g., `IDrawable`, `ISerializable`)
- Method and property declarations only (no implementation)
- No fields allowed
- No constructors or destructors
- Methods are implicitly public

### Method Signatures

```pascal
type
  IDataProcessor = interface
    // Procedure: no return value
    procedure Process(data: String);

    // Function: returns a value
    function Validate(input: String): Boolean;

    // Multiple parameters
    function Calculate(x, y: Integer): Float;

    // No parameters
    function GetStatus: String;
  end;
```

**Important:**
- Must specify complete method signature
- Parameter types required
- Return types required for functions
- Overloading not supported (each method name must be unique)

### Self-Referential Signatures

An interface can use its own type in method parameters, return types, and properties:

```pascal
type INode = interface
  function Next: INode;
  procedure Link(other: INode);
  property Child: INode read Next;
end;
```

The name refers to the interface being declared, with ordinary case-insensitive lookup.
This does not permit self-inheritance or references to interfaces declared later.

### Indexed and Default Properties

Interface properties dispatch their accessor methods on the implementing object:

```pascal
type IValues = interface
  function GetValue(key: String): Integer;
  procedure SetValue(key: String; value: Integer);
  property Values[key: String]: Integer read GetValue write SetValue; default;
end;
```

For an `IValues` reference `values`, `values.Values['count']` and `values['count']`
access the same property. Both forms support reads and assignments. Properties
may declare multiple index parameters, and inherited interface properties remain
available. A child interface's default property takes precedence over its parent's.

The getter takes the declared indices and returns the property type; the setter
takes those indices followed by the new value. Read-only and write-only restrictions
are checked during compilation, as are index types and accessor signatures.

### Interface Aliases

An alias preserves the underlying interface's assignment and dispatch behavior:

```pascal
type IValuesAlias = IValues;
// TValues declares that it implements IValues.
var values: IValuesAlias := TValues.Create;
values['count'] := 3;
```

Direct initialization and later assignment accept objects whose classes implement
the interface, including through an ancestor class. Aliases may be chained and may
hold `nil`; they do not permit assigning an incompatible object.

### Empty Interfaces

```pascal
type
  IMarker = interface
  end;
```

**Use Cases:**
- Marker interfaces for categorization
- Future extension points
- Type constraints

---

## Interface Inheritance

### Single Inheritance

```pascal
type
  IBase = interface
    procedure BaseMethod;
  end;

  IDerived = interface(IBase)
    procedure DerivedMethod;
  end;
```

**Inheritance Rules:**
- Use `interface(IParent)` syntax
- Child interface inherits all parent methods
- Classes implementing `IDerived` must implement both `BaseMethod` and `DerivedMethod`
- Single inheritance only (one parent)

### Inheritance Chain

```pascal
type
  ILevel1 = interface
    procedure Method1;
  end;

  ILevel2 = interface(ILevel1)
    procedure Method2;
  end;

  ILevel3 = interface(ILevel2)
    procedure Method3;
  end;

  // Class implementing ILevel3 must implement all three methods
  TMyClass = class(ILevel3)
  public
    procedure Method1;  // From ILevel1
    procedure Method2;  // From ILevel2
    procedure Method3;  // From ILevel3
  end;
```

**Implementation Details:**
- Method lookup traverses entire inheritance chain
- No circular inheritance allowed
- All ancestor methods must be implemented

---

## Class Implementation

### Implementing a Single Interface

```pascal
type
  IPrintable = interface
    function ToString: String;
  end;

  TDocument = class(IPrintable)
  private
    FTitle: String;
  public
    constructor Create(title: String);
    function ToString: String; virtual;  // Implements IPrintable
  end;

implementation

constructor TDocument.Create(title: String);
begin
  FTitle := title;
end;

function TDocument.ToString: String;
begin
  Result := 'Document: ' + FTitle;
end;
```

**Key Points:**
- List interface after class parent: `class(TParent, IInterface)`
- Implement ALL interface methods
- Methods should be `virtual` for polymorphism
- A class can implement an interface with a private method of its own.
  Calls through the interface remain available. If several overloads share
  a name, only the matching implementation is exempt from the unused-method hint.
- A subclass inherits an interface already implemented by its parent.
  When a subclass adds a new interface, only public ancestor methods
  can satisfy the new contract.

### Implementing Multiple Interfaces

```pascal
type
  IReadable = interface
    function Read: String;
  end;

  IWritable = interface
    procedure Write(data: String);
  end;

  TFile = class(IReadable, IWritable)
  private
    FContent: String;
  public
    function Read: String; virtual;
    procedure Write(data: String); virtual;
  end;

implementation

function TFile.Read: String;
begin
  Result := FContent;
end;

procedure TFile.Write(data: String);
begin
  FContent := data;
end;
```

**Multiple Interface Rules:**
- Separate interfaces with commas: `class(IFoo, IBar, IBaz)`
- Must implement ALL methods from ALL interfaces
- Method name conflicts are allowed (same method can satisfy multiple interfaces)
- Order doesn't matter

### Class Hierarchy with Interfaces

```pascal
type
  IDrawable = interface
    procedure Draw;
  end;

  TShape = class(IDrawable)
  public
    procedure Draw; virtual; abstract;  // Abstract implementation
  end;

  TCircle = class(TShape)
  public
    procedure Draw; override;  // Concrete implementation
  end;

implementation

procedure TCircle.Draw;
begin
  PrintLn('Drawing a circle');
end;
```

**Inheritance + Interfaces:**
- Parent class can declare interface implementation
- Child class inherits the interface
- Child must provide concrete implementation if parent is abstract

---

## Interface Casting

### Object-to-Interface Casting

```pascal
var
  obj: TDocument;
  printable: IPrintable;
begin
  obj := TDocument.Create('Test');

  // Cast object to interface
  printable := obj as IPrintable;

  // Now call via interface
  PrintLn(printable.ToString);
end;
```

**Casting Rules:**
- Use `as` operator: `obj as IInterface`
- Class must implement the interface (checked at runtime)
- Raises error if class doesn't implement interface
- Creates wrapper that holds reference to object

An explicit cast checks the object's actual class, so an object stored in a
`TObject` variable can be cast to an interface implemented by its concrete class.
Implicit assignment still requires the static type to implement the interface.
A nil object or nil interface cast to an interface produces a nil reference.
Interface references can be assigned to the root `IInterface` type; converting
back to a more specific interface requires an explicit cast.

### Interface-to-Interface Casting

```pascal
type
  IBase = interface
    procedure BaseMethod;
  end;

  IDerived = interface(IBase)
    procedure DerivedMethod;
  end;

  TMyClass = class(IDerived)
  public
    procedure BaseMethod;
    procedure DerivedMethod;
  end;

var
  derived: IDerived;
  base: IBase;
  obj: TMyClass;
begin
  obj := TMyClass.Create;

  // Object to derived interface
  derived := obj as IDerived;

  // Upcast: derived to base (always safe)
  base := derived as IBase;

  // Downcast: base to derived (runtime check required)
  derived := base as IDerived;  // OK if original object implements IDerived
end;
```

**Interface Casting Rules:**
- **Upcast (child → parent):** Always safe
- **Downcast (parent → child):** Runtime validation required
- **Unrelated interfaces:** Error if object doesn't implement both

### Interface-to-Object Casting

```pascal
var
  drawable: IDrawable;
  shape: TShape;
begin
  shape := TCircle.Create;
  drawable := shape as IDrawable;

  // Extract underlying object
  shape := drawable as TShape;  // Get back original object

  // Can access object's methods not in interface
  shape.SetColor(255);
end;
```

**Reverse Casting:**
- Interface variables hold reference to original object
- Can cast back to object type
- Must use correct class (or parent class)
- Enables access to non-interface members

An incompatible cast raises a catchable exception with the position of `as`.
Object-to-interface failures report `Class "TName" does not implement interface
"IName"`; interface casts report `Cannot cast interface of "TName" to class
"TTarget"` or `Cannot cast interface of "TName" to interface "ITarget"`.

### Class Targets and Boolean Checks

Class casts and checks accept class names, metaclass variables and expressions
whose declared result is a class reference. The declared target type selects the
check; a target factory is not invoked by `as` or class `is`.

```pascal
var Obj: TObject;
var Target: TClass;
PrintLn(Obj is Target);  // checks TObject; Target is not read
Obj := Obj as Target;
```

Boolean `is` compares Boolean values, including a Variant on the left. A bare
Boolean routine or routine pointer used as its target is called once, just as a
grouped target is. Qualified targets follow lexical lookup: a local value named
`System`, `Internal` or an imported unit takes precedence over that namespace.

Invalid cast targets retain their expression and declared result during compiler
recovery. An assignment supplied by `as` reports its mismatch at `as`; a true
compiler stop suppresses later diagnostics. Experimental bytecode compilation
rejects class `is` checks and unsupported implicit callable reads explicitly.

### Interface Equality

`=` and `<>` compare the underlying object identity, including when the operands
have unrelated interface types. Two interface wrappers around the same object
compare equal; references to different objects compare unequal. Nil interfaces
compare equal to each other and to `nil` on either side. Ordering comparisons
such as `<` are invalid.

A class reference and a compatible interface reference also compare by underlying
object identity, in either operand order. This does not relax the compiler's type
compatibility checks for mixed comparisons.

### Checking Implementations

```pascal
var
  obj: TObject;
begin
  if obj implements IDrawable then
  begin
    var drawable: IDrawable := obj as IDrawable;
    drawable.Draw;
  end;
end;
```

`implements` accepts an object, a class name, or a metaclass variable:

```pascal
PrintLn(TCircle implements IDrawable);
```

It checks explicit interface declarations on the class and its ancestor classes.
Declaring a derived interface alone does not make `implements` report its parent
interface, although an explicit `as` cast can use interface inheritance. Nil
objects and uninitialized metaclass variables return `False`.

---

## Method Dispatch

### How Interface Method Calls Work

```pascal
type
  IAnimal = interface
    function MakeSound: String;
  end;

  TDog = class(IAnimal)
  public
    function MakeSound: String; virtual;
  end;

  TCat = class(IAnimal)
  public
    function MakeSound: String; virtual;
  end;

var
  animal: IAnimal;
begin
  animal := TDog.Create as IAnimal;
  PrintLn(animal.MakeSound);  // Calls TDog.MakeSound → "Woof"

  animal := TCat.Create as IAnimal;
  PrintLn(animal.MakeSound);  // Calls TCat.MakeSound → "Meow"
end;
```

A parameterless function such as `animal.MakeSound` is invoked when its value is needed.
When assigning a method to a variable with a compatible function or procedure type, the
method is captured for a later call.

Runtime errors inside record methods retain the caller location as well as the original
error location. This includes calls through a nil interface stored in a record field.

**Dispatch Mechanism:**
1. Interface variable holds `InterfaceInstance` wrapper
2. Wrapper contains reference to underlying `ObjectInstance`
3. Method call looks up method in underlying object's class
4. Method executed with `Self` bound to underlying object
5. Dynamic dispatch through class hierarchy

### Performance Characteristics

| Operation | Complexity | Notes |
|-----------|-----------|-------|
| Interface cast | O(m) | Where m = # interface methods |
| Method lookup | O(d) | Where d = class inheritance depth |
| Method call | O(1) | After lookup |
| Field access | N/A | Interfaces cannot access fields |

**Optimization Notes:**
- Cast validation can be cached
- Method lookups can be cached
- Future optimizations planned in Stage 9

---

## External Interfaces

### Purpose

External interfaces enable DWScript code to interact with implementations provided outside the script, such as:
- Go runtime functions
- JavaScript interop (for web targets)
- Native platform APIs
- FFI (Foreign Function Interface)

### Declaration Syntax

```pascal
type
  IExternalService = interface external 'JSService'
    procedure Initialize;
    function FetchData(url: String): String;
    procedure Shutdown;
  end;
```

**External Interface Features:**
- `external` keyword marks interface as externally implemented
- Optional external name: `external 'ExternalName'`
- All methods implicitly external
- Cannot be implemented by DWScript classes
- Used for type declarations only

### Usage Example

```pascal
type
  IConsole = interface external 'console'
    procedure log(message: String);
    procedure error(message: String);
    procedure warn(message: String);
  end;

var
  console: IConsole;  // Provided by runtime
begin
  console.log('Hello from DWScript!');
  console.error('This is an error');
end;
```

**Runtime Behavior:**
- Runtime provides implementation (not DWScript code)
- Method calls dispatch to external implementation
- Type checking still applies
- Enables seamless integration with host environment

### External Interface Implementation (Go Side)

**Go runtime integration example:**

```go
// Register external interface implementation
func (i *Interpreter) RegisterExternalInterface(name string, impl ExternalInterface) {
    i.externalInterfaces[name] = impl
}

// External interface implementation
type ConsoleInterface struct{}

func (c *ConsoleInterface) CallMethod(method string, args []Value) Value {
    switch method {
    case "log":
        fmt.Println(args[0].String())
        return nil
    case "error":
        fmt.Fprintln(os.Stderr, "ERROR:", args[0].String())
        return nil
    case "warn":
        fmt.Fprintln(os.Stderr, "WARNING:", args[0].String())
        return nil
    default:
        return NewError("Unknown method: " + method)
    }
}

// Usage
interpreter.RegisterExternalInterface("console", &ConsoleInterface{})
```

**Integration Points:**
- External interfaces registered at runtime
- Method calls routed through dispatcher
- Type conversion between DWScript values and Go values
- Error handling across FFI boundary

---

## Advanced Features

### Interface Variables and Lifetime

An interface variable keeps its implementing object alive. In the AST
interpreter, both `var first: IInterface := Acquire()` and a later
`first := Acquire()` give the variable one reference. A second variable
can keep the object alive after the first is cleared.

```pascal
type TResource = class(IInterface)
  destructor Destroy; override;
  begin
    PrintLn('released');
  end;
end;

function Acquire: IInterface;
begin
  Result := new TResource;
end;

var first: IInterface := Acquire();
var second := first;
first := nil;
PrintLn('still held');
second := nil;
PrintLn('done');
```

This prints `still held`, `released`, then `done` on separate lines.
The final release calls the script destructor. Go's garbage collector
reclaims the backing memory independently.

- A value argument holds its value while later arguments run. A `var`
  argument refers to the caller's slot and observes writes through aliases.
  Passing a field or array element through a method keeps that same slot.
  An override can use a bare `inherited` call to forward the reference
  even if it gives the parameter a different name. The method evaluates
  the index once, and the slot owns one reference to its current value.
  Checked virtual calls use the declared receiver's defaults. Without
  type checking, an explicitly typed variable, parameter, function
  result slot or `Self` retains that class. Other receiver expressions
  can fall back to the runtime class.
  A bare `inherited` passes the parameters as they stand at that point,
  including any changes the override made to a default value.
- Fields, array elements and method pointers hold references. Copying a
  record or fixed array copies its slots. Two variables that share a
  dynamic or associative array keep the same slots alive.
- A discarded call or constructor result lasts through the current
  statement. A loop releases temporaries from its condition on each test.
- When a routine returns or raises, it releases its own variables and
  value arguments in reverse declaration order. A successful call keeps
  its result alive for the caller. A failed call releases the result
  along with the other locals. A write through a `var` argument survives.
- An exception has its own reference until the handler finishes, even
  during a `finally` block or a call to `Destroy`. A destructor that
  raises replaces the pending exception or interrupts an early exit.
  The handler's locals can still read `ExceptObject` as they go away.
- At program exit the interpreter runs unit finalizers, then releases
  main variables, private and public unit variables and static fields.
  Each scope releases variables in reverse declaration order.
  A destructor can assign a new reference to a slot already visited.
  The interpreter preserves the shape of array and record slots and
  revisits them after a write. Repeatedly creating new references during
  cleanup beyond the configured recursion limit raises a script error.
  An existing chain of cycles can exceed that length.
- Explicit `Free` ends the object's lifetime even when aliases remain.
  Automatic cleanup skips a second call to `Destroy`.
- A cycle through object fields can delay destruction until program exit.
  The interpreter checks for cycles after releasing script bindings.
  A host reference keeps the reachable objects alive until the host
  releases it. Clear a link explicitly to release a cycle earlier.

If initialization fails, only units that finished initializing run their
finalizers. An exception in one finalizer leaves the others free to run.
The engine and CLI report the first finalizer failure. Output produced
before the failure and during cleanup is available through the usual
output writer, including in the CLI test envelope.

### Polymorphic Collections

```pascal
type
  IShape = interface
    procedure Draw;
    function GetArea: Float;
  end;

  TShapeList = array of IShape;

var
  shapes: TShapeList;
begin
  SetLength(shapes, 3);
  shapes[0] := TCircle.Create as IShape;
  shapes[1] := TRectangle.Create as IShape;
  shapes[2] := TTriangle.Create as IShape;

  for var i := 0 to Length(shapes) - 1 do
  begin
    shapes[i].Draw;  // Polymorphic call
    PrintLn('Area: ', shapes[i].GetArea);
  end;
end;
```

**Use Cases:**
- Heterogeneous collections
- Plugin architectures
- Strategy pattern implementations
- Observer patterns

### Interface as Method Parameters

```pascal
type
  IComparable = interface
    function CompareTo(other: IComparable): Integer;
  end;

procedure Sort(items: array of IComparable);
begin
  // Generic sorting algorithm using CompareTo
  // Works with any class implementing IComparable
end;

type
  TNumber = class(IComparable)
  private
    FValue: Integer;
  public
    constructor Create(value: Integer);
    function CompareTo(other: IComparable): Integer;
  end;

var
  numbers: array[0..2] of IComparable;
begin
  numbers[0] := TNumber.Create(5) as IComparable;
  numbers[1] := TNumber.Create(2) as IComparable;
  numbers[2] := TNumber.Create(8) as IComparable;

  Sort(numbers);  // Polymorphic sorting
end;
```

**Benefits:**
- Generic algorithms
- Dependency injection
- Testability (mock implementations)

---

## Best Practices

### 1. Interface Naming

```pascal
// ✅ Good: Descriptive names with I prefix
type
  ISerializable = interface
  IComparable = interface
  IDisposable = interface

// ❌ Avoid: Generic or unclear names
type
  Interface1 = interface
  IStuff = interface
  IData = interface
```

### 2. Interface Granularity

```pascal
// ✅ Good: Small, focused interfaces
type
  IReadable = interface
    function Read: String;
  end;

  IWritable = interface
    procedure Write(data: String);
  end;

  ISeekable = interface
    procedure Seek(position: Integer);
  end;

// ❌ Avoid: Large, unfocused interfaces
type
  IEverything = interface
    function Read: String;
    procedure Write(data: String);
    procedure Seek(position: Integer);
    function GetSize: Integer;
    procedure SetSize(size: Integer);
    function IsEOF: Boolean;
    // ... 20 more methods
  end;
```

**Principle:** Interface Segregation (ISP)
- Clients shouldn't depend on methods they don't use
- Prefer multiple small interfaces over one large interface
- Classes can implement multiple small interfaces as needed

### 3. Use Interfaces for Dependencies

```pascal
// ✅ Good: Depend on interface
type
  ILogger = interface
    procedure Log(message: String);
  end;

  TApplication = class
  private
    FLogger: ILogger;
  public
    constructor Create(logger: ILogger);
    procedure DoWork;
  end;

// ❌ Avoid: Depend on concrete class
type
  TApplication = class
  private
    FLogger: TFileLogger;  // Tight coupling
  public
    constructor Create;
    procedure DoWork;
  end;
```

**Benefits:**
- Easier testing (mock logger)
- Flexible implementations (file, console, network logger)
- Loose coupling

### 4. Mark Implementation Methods as Virtual

```pascal
// ✅ Good: Virtual methods enable polymorphism
type
  TMyClass = class(IMyInterface)
  public
    procedure DoWork; virtual;  // Can be overridden
  end;

// ❌ Avoid: Non-virtual interface methods
type
  TMyClass = class(IMyInterface)
  public
    procedure DoWork;  // Cannot be overridden
  end;
```

### 5. Document Interface Contracts

```pascal
type
  /// <summary>
  /// Represents an object that can be saved to persistent storage
  /// </summary>
  IStorable = interface
    /// <summary>
    /// Saves the object state
    /// </summary>
    /// <returns>True if save succeeded, False otherwise</returns>
    function Save: Boolean;

    /// <summary>
    /// Loads the object state
    /// </summary>
    /// <returns>True if load succeeded, False otherwise</returns>
    function Load: Boolean;
  end;
```

---

## Complete Examples

### Example 1: Plugin Architecture

```pascal
type
  IPlugin = interface
    function GetName: String;
    function GetVersion: String;
    procedure Initialize;
    procedure Execute;
    procedure Shutdown;
  end;

  TPluginManager = class
  private
    FPlugins: array of IPlugin;
  public
    procedure RegisterPlugin(plugin: IPlugin);
    procedure InitializeAll;
    procedure ExecuteAll;
    procedure ShutdownAll;
  end;

  TLoggingPlugin = class(IPlugin)
  public
    function GetName: String;
    function GetVersion: String;
    procedure Initialize;
    procedure Execute;
    procedure Shutdown;
  end;

  TAnalyticsPlugin = class(IPlugin)
  public
    function GetName: String;
    function GetVersion: String;
    procedure Initialize;
    procedure Execute;
    procedure Shutdown;
  end;

implementation

procedure TPluginManager.RegisterPlugin(plugin: IPlugin);
begin
  SetLength(FPlugins, Length(FPlugins) + 1);
  FPlugins[Length(FPlugins) - 1] := plugin;
end;

procedure TPluginManager.InitializeAll;
begin
  for var i := 0 to Length(FPlugins) - 1 do
  begin
    PrintLn('Initializing: ', FPlugins[i].GetName);
    FPlugins[i].Initialize;
  end;
end;

procedure TPluginManager.ExecuteAll;
begin
  for var i := 0 to Length(FPlugins) - 1 do
    FPlugins[i].Execute;
end;

// Usage
var
  manager: TPluginManager;
begin
  manager := TPluginManager.Create;

  manager.RegisterPlugin(TLoggingPlugin.Create as IPlugin);
  manager.RegisterPlugin(TAnalyticsPlugin.Create as IPlugin);

  manager.InitializeAll;
  manager.ExecuteAll;
  manager.ShutdownAll;
end;
```

### Example 2: Strategy Pattern

```pascal
type
  ICompressionStrategy = interface
    function Compress(data: String): String;
    function Decompress(data: String): String;
  end;

  TZipCompression = class(ICompressionStrategy)
  public
    function Compress(data: String): String;
    function Decompress(data: String): String;
  end;

  TGzipCompression = class(ICompressionStrategy)
  public
    function Compress(data: String): String;
    function Decompress(data: String): String;
  end;

  TFileArchiver = class
  private
    FStrategy: ICompressionStrategy;
  public
    constructor Create(strategy: ICompressionStrategy);
    procedure SetStrategy(strategy: ICompressionStrategy);
    function Archive(files: array of String): String;
  end;

implementation

constructor TFileArchiver.Create(strategy: ICompressionStrategy);
begin
  FStrategy := strategy;
end;

procedure TFileArchiver.SetStrategy(strategy: ICompressionStrategy);
begin
  FStrategy := strategy;
end;

function TFileArchiver.Archive(files: array of String): String;
begin
  var data := ConcatenateFiles(files);
  Result := FStrategy.Compress(data);
end;

// Usage
var
  archiver: TFileArchiver;
begin
  // Use ZIP compression
  archiver := TFileArchiver.Create(TZipCompression.Create as ICompressionStrategy);
  var zipArchive := archiver.Archive(['file1.txt', 'file2.txt']);

  // Switch to GZIP compression
  archiver.SetStrategy(TGzipCompression.Create as ICompressionStrategy);
  var gzipArchive := archiver.Archive(['file3.txt', 'file4.txt']);
end;
```

### Example 3: Observer Pattern

```pascal
type
  IObserver = interface
    procedure Update(subject: ISubject);
  end;

  ISubject = interface
    procedure Attach(observer: IObserver);
    procedure Detach(observer: IObserver);
    procedure Notify;
  end;

  TDataModel = class(ISubject)
  private
    FObservers: array of IObserver;
    FData: String;
  public
    procedure SetData(data: String);
    function GetData: String;
    procedure Attach(observer: IObserver);
    procedure Detach(observer: IObserver);
    procedure Notify;
  end;

  TChartView = class(IObserver)
  public
    procedure Update(subject: ISubject);
  end;

  TTableView = class(IObserver)
  public
    procedure Update(subject: ISubject);
  end;

implementation

procedure TDataModel.SetData(data: String);
begin
  FData := data;
  Notify;  // Notify all observers
end;

procedure TDataModel.Attach(observer: IObserver);
begin
  SetLength(FObservers, Length(FObservers) + 1);
  FObservers[Length(FObservers) - 1] := observer;
end;

procedure TDataModel.Notify;
begin
  for var i := 0 to Length(FObservers) - 1 do
    FObservers[i].Update(Self as ISubject);
end;

procedure TChartView.Update(subject: ISubject);
begin
  PrintLn('Chart updated with new data');
  // Redraw chart
end;

procedure TTableView.Update(subject: ISubject);
begin
  PrintLn('Table updated with new data');
  // Refresh table
end;

// Usage
var
  model: TDataModel;
  chart: IObserver;
  table: IObserver;
begin
  model := TDataModel.Create;

  chart := TChartView.Create as IObserver;
  table := TTableView.Create as IObserver;

  model.Attach(chart);
  model.Attach(table);

  model.SetData('New data');  // Both views notified and updated
end;
```

---

## Summary

### Interface Capabilities

✅ **Implemented and Tested:**
- Interface declarations with methods
- Interface inheritance (single)
- Class implements multiple interfaces
- Object-to-interface casting
- Interface-to-interface casting
- Interface-to-object casting
- Polymorphic method dispatch
- External interfaces for FFI
- Interface variables and lifetime management
- Interface method calls

### Performance

| Feature | Status | Coverage |
|---------|--------|----------|
| Interface parsing | ✅ Complete | 100% |
| Interface semantic analysis | ✅ Complete | 81.7% |
| Interface runtime | ✅ Complete | 98.3% |
| Interface casting | ✅ Complete | 100% |
| Method dispatch | ✅ Complete | 100% |

### Compatibility

The canonical `InterfacesPass` fixtures exercise the complete compile/run path, including
diagnostics: **33/33 pass** as of 2026-09-22. Indexed/default properties, upstream runner
options for dictionary-dependent hints, compatible mixed class/interface comparisons, and
direct object assignment to interface aliases are covered by fixtures and compile/run regressions.
See [the September progress log](../history/progress-log-2026-09.md).

The [direct interpreter tests](../../internal/interp/interface_reference_test.go) use
[`testdata/interfaces/`](../../testdata/interfaces/). They exercise parsing and execution
separately from semantic analysis. The directory must contain scripts, and every script
must parse, including `intf_in_record.pas`, which expects a runtime error.

Five declaration scripts omit the expected `.txt` file and must produce no output.
They are `declare_emtpy_interface.pas`, `declare_interface.pas`, `implement_interface1.pas`,
`interface_inheritance_declare.pas` and `interface_inheritance_declare_ex.pas`.
The spelling of `emtpy` matches the upstream filename. The other scripts require
their expected output files. See the generated
[fixture status](../../testdata/fixtures/TEST_STATUS.md) for current compatibility counts.
