package tla

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/maphash"
	"math"
	"reflect"
	"sort"
	"sync"
)

// digest is a 128-bit state or history fingerprint.
type digest [16]byte

// Fingerprints only need to be stable within one process, so a seeded
// non-cryptographic hash is enough; two independent seeds give 128 bits.
var seedA, seedB = maphash.MakeSeed(), maphash.MakeSeed()

func sum(b []byte) digest {
	var d digest
	binary.LittleEndian.PutUint64(d[:8], maphash.Bytes(seedA, b))
	binary.LittleEndian.PutUint64(d[8:], maphash.Bytes(seedB, b))
	return d
}

// modelError is raised (as a panic on the scheduler goroutine) for problems in
// the model itself rather than property violations: values the checker cannot
// fingerprint, nondeterminism, misuse of the API.
type modelError struct{ msg string }

func (e *modelError) Error() string { return e.msg }

func modelErrorf(format string, args ...any) *modelError {
	return &modelError{msg: fmt.Sprintf(format, args...)}
}

const maxValueDepth = 64

// encoder writes a canonical, type-tagged byte encoding of Go values. Two
// values of the same static type encode to the same bytes exactly when they
// are deeply equal, which is what makes state fingerprints sound.
type encoder struct {
	buf []byte
}

func (e *encoder) reset()          { e.buf = e.buf[:0] }
func (e *encoder) byte(b byte)     { e.buf = append(e.buf, b) }
func (e *encoder) uint(u uint64)   { e.buf = binary.AppendUvarint(e.buf, u) }
func (e *encoder) int(i int64)     { e.buf = binary.AppendVarint(e.buf, i) }
func (e *encoder) raw(b []byte)    { e.buf = append(e.buf, b...) }
func (e *encoder) string(s string) { e.uint(uint64(len(s))); e.buf = append(e.buf, s...) }
func (e *encoder) bool(b bool) {
	if b {
		e.byte(1)
	} else {
		e.byte(0)
	}
}

// any encodes an arbitrary value held in an interface.
func (e *encoder) any(v any) {
	e.value(reflect.ValueOf(v), 0)
}

func (e *encoder) value(v reflect.Value, depth int) {
	if !v.IsValid() {
		e.byte(0xff) // untyped nil
		return
	}
	if depth > maxValueDepth {
		panic(modelErrorf("value of type %s is nested more than %d levels deep (is it cyclic?); the checker cannot fingerprint it", v.Type(), maxValueDepth))
	}
	switch v.Kind() {
	case reflect.Bool:
		e.bool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.int(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		e.uint(v.Uint())
	case reflect.Float32, reflect.Float64:
		e.uint(math.Float64bits(v.Float()))
	case reflect.Complex64, reflect.Complex128:
		c := v.Complex()
		e.uint(math.Float64bits(real(c)))
		e.uint(math.Float64bits(imag(c)))
	case reflect.String:
		e.string(v.String())
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			e.value(v.Index(i), depth+1)
		}
	case reflect.Slice:
		if v.IsNil() {
			e.byte(0)
			return
		}
		e.byte(1)
		e.uint(uint64(v.Len()))
		for i := 0; i < v.Len(); i++ {
			e.value(v.Index(i), depth+1)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			e.value(v.Field(i), depth+1)
		}
	case reflect.Map:
		if v.IsNil() {
			e.byte(0)
			return
		}
		e.byte(1)
		type kv struct{ k, v []byte }
		pairs := make([]kv, 0, v.Len())
		it := v.MapRange()
		for it.Next() {
			var ke, ve encoder
			ke.value(it.Key(), depth+1)
			ve.value(it.Value(), depth+1)
			pairs = append(pairs, kv{ke.buf, ve.buf})
		}
		sort.Slice(pairs, func(i, j int) bool { return bytes.Compare(pairs[i].k, pairs[j].k) < 0 })
		e.uint(uint64(len(pairs)))
		for _, p := range pairs {
			e.uint(uint64(len(p.k)))
			e.raw(p.k)
			e.uint(uint64(len(p.v)))
			e.raw(p.v)
		}
	case reflect.Pointer:
		if v.IsNil() {
			e.byte(0)
			return
		}
		e.byte(1)
		e.value(v.Elem(), depth+1)
	case reflect.Interface:
		if v.IsNil() {
			e.byte(0)
			return
		}
		e.byte(1)
		e.string(v.Elem().Type().String())
		e.value(v.Elem(), depth+1)
	default:
		panic(modelErrorf("cannot fingerprint a value of kind %s (type %s): model state may hold numbers, strings, bools, structs, arrays, slices, maps and pointers to those, but not funcs, channels or unsafe pointers", v.Kind(), v.Type()))
	}
}

func encodeOne(v any) []byte {
	var e encoder
	e.any(v)
	return e.buf
}

var needsCopyCache sync.Map // reflect.Type -> bool

// needsCopy reports whether values of type t can alias memory, so that handing
// one out without copying would let a goroutine change shared state without
// the scheduler seeing it.
func needsCopy(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Pointer, reflect.Interface:
		return true
	case reflect.Array, reflect.Struct:
		// may contain references; consult the cache below
	default:
		return false
	}
	if c, ok := needsCopyCache.Load(t); ok {
		return c.(bool)
	}
	needsCopyCache.Store(t, false) // breaks recursion on self-referential types
	var r bool
	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Pointer, reflect.Interface:
		r = true
	case reflect.Array:
		r = needsCopy(t.Elem())
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if needsCopy(t.Field(i).Type) {
				r = true
				break
			}
		}
	}
	needsCopyCache.Store(t, r)
	return r
}

// deepCopy returns a copy of v that shares no slices, maps or pointers with
// it, so model state has value semantics. Unexported struct fields that hold
// references are copied shallowly (reflection cannot set them).
func deepCopy[T any](v T) T {
	rv := reflect.ValueOf(&v).Elem()
	if !needsCopy(rv.Type()) {
		return v
	}
	out := reflect.New(rv.Type()).Elem()
	copyInto(out, rv, 0)
	return out.Interface().(T)
}

func copyInto(dst, src reflect.Value, depth int) {
	if depth > maxValueDepth {
		panic(modelErrorf("value of type %s is nested more than %d levels deep (is it cyclic?); the checker cannot copy it", src.Type(), maxValueDepth))
	}
	switch src.Kind() {
	case reflect.Slice:
		if src.IsNil() {
			return
		}
		s := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		for i := 0; i < src.Len(); i++ {
			copyInto(s.Index(i), src.Index(i), depth+1)
		}
		dst.Set(s)
	case reflect.Map:
		if src.IsNil() {
			return
		}
		m := reflect.MakeMapWithSize(src.Type(), src.Len())
		it := src.MapRange()
		for it.Next() {
			k := reflect.New(src.Type().Key()).Elem()
			copyInto(k, it.Key(), depth+1)
			v := reflect.New(src.Type().Elem()).Elem()
			copyInto(v, it.Value(), depth+1)
			m.SetMapIndex(k, v)
		}
		dst.Set(m)
	case reflect.Pointer:
		if src.IsNil() {
			return
		}
		p := reflect.New(src.Type().Elem())
		copyInto(p.Elem(), src.Elem(), depth+1)
		dst.Set(p)
	case reflect.Interface:
		if src.IsNil() {
			return
		}
		inner := reflect.New(src.Elem().Type()).Elem()
		copyInto(inner, src.Elem(), depth+1)
		dst.Set(inner)
	case reflect.Struct:
		dst.Set(src)
		for i := 0; i < src.NumField(); i++ {
			if dst.Field(i).CanSet() && needsCopy(src.Type().Field(i).Type) {
				f := reflect.New(src.Type().Field(i).Type).Elem()
				copyInto(f, src.Field(i), depth+1)
				dst.Field(i).Set(f)
			}
		}
	case reflect.Array:
		dst.Set(src)
		if needsCopy(src.Type().Elem()) {
			for i := 0; i < src.Len(); i++ {
				copyInto(dst.Index(i), src.Index(i), depth+1)
			}
		}
	default:
		dst.Set(src)
	}
}

func show(v any) string { return fmt.Sprintf("%v", v) }

// lazyValue defers formatting a value until a trace is actually printed.
type lazyValue struct{ v any }

func (l lazyValue) String() string { return show(l.v) }

func lazy(v any) lazyValue { return lazyValue{v} }
