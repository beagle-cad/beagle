package editor

import (
	"reflect"
	"unsafe"

	"beagle/internal/eagle"
)

// cloneMap maps the pointers of a drawing to their copies: objects, and
// the slice fields that hold objects (for Ref.Items).
type cloneMap map[any]any

// cloneFile deep-copies a drawing and returns the copy with the map from
// old to new pointers.
func cloneFile(f *eagle.File) (*eagle.File, cloneMap) {
	c := cloner{m: cloneMap{}, seen: map[ptrKey]reflect.Value{}}
	dst := reflect.New(reflect.TypeOf(*f)).Elem()
	c.copy(dst, reflect.ValueOf(f).Elem())
	out := dst.Addr().Interface().(*eagle.File)
	c.m[any(f)] = any(out)
	return out, c.m
}

type ptrKey struct {
	t reflect.Type
	p uintptr
}

type cloner struct {
	m    cloneMap
	seen map[ptrKey]reflect.Value
}

// copy copies src into the settable dst of the same type.
func (c *cloner) copy(dst, src reflect.Value) {
	switch src.Kind() {
	case reflect.Pointer:
		if src.IsNil() {
			return
		}
		k := ptrKey{src.Type(), src.Pointer()}
		if v, ok := c.seen[k]; ok {
			dst.Set(v)
			return
		}
		n := reflect.New(src.Type().Elem())
		c.seen[k] = n
		c.m[src.Interface()] = n.Interface()
		c.copy(n.Elem(), src.Elem())
		dst.Set(n)
	case reflect.Interface:
		if src.IsNil() {
			return
		}
		in := src.Elem()
		v := reflect.New(in.Type()).Elem()
		c.copy(v, in)
		dst.Set(v)
	case reflect.Struct:
		for i := 0; i < src.NumField(); i++ {
			sf, df := src.Field(i), dst.Field(i)
			if !df.CanSet() {
				sf = reflect.NewAt(sf.Type(), unsafe.Pointer(sf.UnsafeAddr())).Elem()
				df = reflect.NewAt(df.Type(), unsafe.Pointer(df.UnsafeAddr())).Elem()
			}
			if sf.Kind() == reflect.Slice {
				c.m[sf.Addr().Interface()] = df.Addr().Interface()
			}
			c.copy(df, sf)
		}
	case reflect.Slice:
		if src.IsNil() {
			return
		}
		n := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		for i := 0; i < src.Len(); i++ {
			c.copy(n.Index(i), src.Index(i))
		}
		dst.Set(n)
	case reflect.Array:
		for i := 0; i < src.Len(); i++ {
			c.copy(dst.Index(i), src.Index(i))
		}
	case reflect.Map:
		if src.IsNil() {
			return
		}
		n := reflect.MakeMapWithSize(src.Type(), src.Len())
		it := src.MapRange()
		for it.Next() {
			v := reflect.New(it.Value().Type()).Elem()
			c.copy(v, it.Value())
			n.SetMapIndex(it.Key(), v)
		}
		dst.Set(n)
	default:
		dst.Set(src)
	}
}

// ref returns r with its pointers moved to the copy.
func (m cloneMap) ref(r Ref) Ref {
	look := func(p any) any {
		if p == nil {
			return nil
		}
		if n, ok := m[p]; ok {
			return n
		}
		return p
	}
	r.Obj, r.Owner = look(r.Obj), look(r.Owner)
	if r.Seg != nil {
		r.Seg, _ = look(r.Seg).(*eagle.Segment)
	}
	if r.Items != nil {
		r.Items, _ = look(r.Items).(*[]eagle.Elem)
	}
	return r
}

func (m cloneMap) group(g []groupItem) []groupItem {
	out := make([]groupItem, len(g))
	for i, x := range g {
		out[i] = x
		out[i].Ref = m.ref(x.Ref)
	}
	return out
}
