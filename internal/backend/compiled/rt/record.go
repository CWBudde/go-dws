package rt

// Record is inline field storage in declaration order.
type Record struct {
	Fields   []Cell
	typ      ID
	borrowed bool
}

// NewRecord creates distinct storage for every field, including nested
// record and array defaults.
func (r *Runtime) NewRecord(t ID) *Record {
	if !r.kind(t, RecordKind) {
		r.Fail("Invalid record type")
		return nil
	}
	fields := r.Types[t].Fields
	rec := &Record{typ: t, Fields: make([]Cell, len(fields))}
	for i, field := range fields {
		rec.Fields[i].Value = r.Initial(field.Type)
	}
	return rec
}

// Field projects a field of a record or class. A field reached
// through another address follows changes to the enclosing storage.
func (r *Runtime) Field(base any, declaring, index ID) *Cell {
	return r.projection(func(r *Runtime, write bool) (*Cell, bool) {
		v := r.projectionBase(base, write)
		if r.Failed() {
			return nil, false
		}
		switch x := v.(type) {
		case *Record:
			if x != nil && x.typ == declaring && uint64(index) < uint64(len(x.Fields)) {
				return &x.Fields[index], !x.borrowed
			}
		case *Object:
			return r.ObjectField(x, declaring, index), true
		case nil:
			return r.ObjectField(nil, declaring, index), true
		}
		r.Fail("Invalid field address")
		return nil, false
	})
}

func (rec *Record) retain(r *Runtime) {
	if rec != nil {
		rec.borrowed = false
		r.retainCells(rec.Fields)
	}
}

func (rec *Record) release(r *Runtime) {
	if rec != nil {
		r.Drop(rec.Fields)
	}
}
