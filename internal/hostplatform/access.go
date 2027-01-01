package hostplatform

// Access is the executing engine's immutable selection of script services.
// Nil keeps the historical unrestricted behavior. A non-nil zero value denies
// all services here. Compiler inputs and the output writer are separate.
type Access struct {
	ReadFiles  bool
	WriteFiles bool
}
