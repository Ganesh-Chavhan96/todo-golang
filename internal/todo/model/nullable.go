package model

// Nullable is a field of a patch that can also be cleared. It tells apart an
// omitted field (the zero Nullable), a null and a value.
type Nullable[T any] struct {
	Set   bool // the field was sent
	Null  bool // it was sent as null; Value is the zero T
	Value T
}

// Ptr returns the new value of a sent field: nil for null, and otherwise a
// pointer to a copy of Value. Check Set first, because it is nil for an omitted
// field too.
func (n Nullable[T]) Ptr() *T {
	if !n.Set || n.Null {
		return nil
	}
	return &n.Value
}
