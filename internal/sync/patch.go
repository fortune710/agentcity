package citysync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

var (
	// ErrBadPatch means a patch cannot be applied to a document.
	ErrBadPatch = errors.New("the patch cannot be applied")
	// ErrStalePatch means a patch was made for a document that differs from
	// this one: what it names is not there.
	ErrStalePatch = fmt.Errorf("%w to this version of the city", ErrBadPatch)
)

// Op is one RFC 6902 operation. Only add, remove and replace on object members
// are used: lists are replaced whole.
type Op struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value,omitempty"`
}

var (
	escapePointer   = strings.NewReplacer("~", "~0", "/", "~1")
	unescapePointer = strings.NewReplacer("~1", "/", "~0", "~")
)

// Diff returns the operations that turn from into to.
func Diff(from, to Document) ([]Op, error) {
	a, err := tree(from)
	if err != nil {
		return nil, err
	}
	b, err := tree(to)
	if err != nil {
		return nil, err
	}
	var ops []Op
	if err := diff(&ops, "", a, b); err != nil {
		return nil, err
	}
	return ops, nil
}

func diff(ops *[]Op, at string, from, to map[string]any) error {
	keys := make([]string, 0, len(from)+len(to))
	for _, m := range []map[string]any{from, to} {
		for key := range m {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		before, had := from[key]
		after, has := to[key]
		pointer := at + "/" + escapePointer.Replace(key)
		if had && has {
			a, aIsObject := before.(map[string]any)
			b, bIsObject := after.(map[string]any)
			if aIsObject && bIsObject {
				if err := diff(ops, pointer, a, b); err != nil {
					return err
				}
				continue
			}
			if reflect.DeepEqual(before, after) {
				continue
			}
		}
		op := Op{Op: "remove", Path: pointer}
		if has {
			value, err := json.Marshal(after)
			if err != nil {
				return fmt.Errorf("encode patch: %w", err)
			}
			op.Op, op.Value = "add", value
			if had {
				op.Op = "replace"
			}
		}
		*ops = append(*ops, op)
	}
	return nil
}

// Apply returns doc with ops applied. doc itself is left alone. Anything that
// is not a Document afterwards is refused, so a patch cannot add a field.
func Apply(doc Document, ops []Op) (Document, error) {
	root, err := tree(doc)
	if err != nil {
		return Document{}, err
	}
	for i, op := range ops {
		if err := apply(root, op); errors.Is(err, errMissing) {
			return Document{}, fmt.Errorf("%w: operation %d: %w", ErrStalePatch, i, err)
		} else if err != nil {
			return Document{}, fmt.Errorf("%w: operation %d: %w", ErrBadPatch, i, err)
		}
	}
	raw, err := json.Marshal(root)
	if err != nil {
		return Document{}, fmt.Errorf("%w: %w", ErrBadPatch, err)
	}
	var out Document
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return Document{}, fmt.Errorf("%w: the result is not a city", ErrBadPatch)
	}
	return out, nil
}

var errMissing = errors.New("there is nothing at the path")

func apply(root map[string]any, op Op) error {
	if op.Op != "add" && op.Op != "remove" && op.Op != "replace" {
		return errors.New("only add, remove and replace are supported")
	}
	rest, ok := strings.CutPrefix(op.Path, "/")
	if !ok {
		return errors.New("the path is not a pointer into the city")
	}
	parts := strings.Split(rest, "/")
	parent := root
	for _, part := range parts[:len(parts)-1] {
		value := parent[unescapePointer.Replace(part)]
		next, ok := value.(map[string]any)
		switch {
		case ok:
		case value == nil:
			return errMissing
		default:
			return errors.New("the path goes through a value that has nothing under it")
		}
		parent = next
	}
	key := unescapePointer.Replace(parts[len(parts)-1])
	if _, exists := parent[key]; !exists && op.Op != "add" {
		return errMissing
	}
	if op.Op == "remove" {
		delete(parent, key)
		return nil
	}
	var value any
	if err := decode(op.Value, &value); err != nil {
		return errors.New("the value is missing or not JSON")
	}
	parent[key] = value
	return nil
}

// tree is doc as plain JSON objects.
func tree(doc Document) (map[string]any, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("encode city: %w", err)
	}
	var out map[string]any
	if err := decode(raw, &out); err != nil {
		return nil, fmt.Errorf("decode city: %w", err)
	}
	return out, nil
}

// decode keeps numbers as written, so that large ones do not lose digits.
func decode(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}
