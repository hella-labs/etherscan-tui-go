package abi

import (
	"fmt"
	"strconv"
	"strings"
)

type kind int

const (
	kindUint kind = iota
	kindInt
	kindAddress
	kindBool
	kindFixedBytes
	kindBytes
	kindString
	kindSlice
	kindArray
	kindTuple
)

// Type is a parsed Solidity ABI type.
type Type struct {
	kind       kind
	size       int        // bits for (u)intN, bytes for bytesN
	length     int        // length of a fixed-size array
	elem       *Type      // element type of a slice or array
	components []Argument // fields of a tuple
	display    string     // type as written in the ABI, e.g. "tuple[]"
}

// parseType parses an ABI type string such as "uint256", "address[]" or "tuple[2]".
func parseType(s string, components []jsonArgument) (Type, error) {
	if strings.HasSuffix(s, "]") {
		open := strings.LastIndex(s, "[")
		if open < 0 {
			return Type{}, fmt.Errorf("invalid type %q", s)
		}
		elem, err := parseType(s[:open], components)
		if err != nil {
			return Type{}, err
		}
		dim := s[open+1 : len(s)-1]
		if dim == "" {
			return Type{kind: kindSlice, elem: &elem, display: s}, nil
		}
		n, err := strconv.Atoi(dim)
		if err != nil || n < 0 {
			return Type{}, fmt.Errorf("invalid array length in %q", s)
		}
		return Type{kind: kindArray, length: n, elem: &elem, display: s}, nil
	}

	switch {
	case s == "tuple":
		args, err := parseArguments(components)
		if err != nil {
			return Type{}, err
		}
		return Type{kind: kindTuple, components: args, display: s}, nil
	case s == "address":
		return Type{kind: kindAddress, display: s}, nil
	case s == "bool":
		return Type{kind: kindBool, display: s}, nil
	case s == "string":
		return Type{kind: kindString, display: s}, nil
	case s == "bytes":
		return Type{kind: kindBytes, display: s}, nil
	case s == "function": // 20-byte address + 4-byte selector
		return Type{kind: kindFixedBytes, size: 24, display: s}, nil
	case strings.HasPrefix(s, "bytes"):
		n, err := strconv.Atoi(strings.TrimPrefix(s, "bytes"))
		if err != nil || n < 1 || n > wordSize {
			return Type{}, fmt.Errorf("invalid type %q", s)
		}
		return Type{kind: kindFixedBytes, size: n, display: s}, nil
	case strings.HasPrefix(s, "uint"), strings.HasPrefix(s, "int"):
		k, bits := kindUint, strings.TrimPrefix(s, "uint")
		if strings.HasPrefix(s, "int") {
			k, bits = kindInt, strings.TrimPrefix(s, "int")
		}
		n := 256
		if bits != "" {
			var err error
			if n, err = strconv.Atoi(bits); err != nil || n < 8 || n > 256 || n%8 != 0 {
				return Type{}, fmt.Errorf("invalid type %q", s)
			}
		}
		return Type{kind: k, size: n, display: s}, nil
	default:
		return Type{}, fmt.Errorf("unsupported type %q", s)
	}
}

// canonical returns the type as used in selector computation, e.g. "(address,uint256)[]".
func (t Type) canonical() string {
	switch t.kind {
	case kindSlice:
		return t.elem.canonical() + "[]"
	case kindArray:
		return t.elem.canonical() + "[" + strconv.Itoa(t.length) + "]"
	case kindTuple:
		parts := make([]string, len(t.components))
		for i, c := range t.components {
			parts[i] = c.Type.canonical()
		}
		return "(" + strings.Join(parts, ",") + ")"
	case kindUint:
		return "uint" + strconv.Itoa(t.size)
	case kindInt:
		return "int" + strconv.Itoa(t.size)
	default:
		return t.display
	}
}

// isDynamic reports whether the type is encoded in the tail (referenced by an offset).
func (t Type) isDynamic() bool {
	switch t.kind {
	case kindString, kindBytes, kindSlice:
		return true
	case kindArray:
		return t.elem.isDynamic()
	case kindTuple:
		for _, c := range t.components {
			if c.Type.isDynamic() {
				return true
			}
		}
	}
	return false
}

// headSize is the number of bytes a static type occupies in the head.
func (t Type) headSize() int {
	switch t.kind {
	case kindArray:
		return t.length * t.elem.headSize()
	case kindTuple:
		size := 0
		for _, c := range t.components {
			size += c.Type.headSize()
		}
		return size
	default:
		return wordSize
	}
}

func componentTypes(args []Argument) []Type {
	types := make([]Type, len(args))
	for i, a := range args {
		types[i] = a.Type
	}
	return types
}
