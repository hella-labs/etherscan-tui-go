// Package abi decodes Ethereum transaction input data (calldata) using a contract's JSON ABI.
package abi

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"golang.org/x/crypto/sha3"
)

const (
	// wordSize is the size in bytes of one ABI-encoded word.
	wordSize = 32
	// selectorSize is the size in bytes of a function selector (MethodID).
	selectorSize = 4
)

var (
	// ErrNoSelector is returned when the input is too short to contain a MethodID.
	ErrNoSelector = errors.New("input is shorter than a 4-byte MethodID")
	// ErrUnknownMethod is returned when no function in the ABI matches the MethodID.
	ErrUnknownMethod = errors.New("no function in the contract ABI matches the MethodID")
)

// Method is a contract function parsed from a JSON ABI.
type Method struct {
	Name     string
	Inputs   []Argument
	Selector [selectorSize]byte
}

// Argument is a named, typed function parameter.
type Argument struct {
	Name string
	Type Type
}

// Param is one decoded function parameter.
type Param struct {
	Name  string
	Type  string
	Value string
}

// Call is a fully decoded function call.
type Call struct {
	MethodID  string
	Name      string
	Signature string // e.g. "transfer(address to, uint256 amount)"
	Params    []Param
}

// Raw is calldata split into its MethodID and 32-byte words, used when no ABI is available.
type Raw struct {
	MethodID string
	Words    []string
}

// jsonArgument mirrors an ABI parameter in the Solidity JSON ABI format.
type jsonArgument struct {
	Name       string         `json:"name"`
	Type       string         `json:"type"`
	Components []jsonArgument `json:"components,omitzero"`
}

// jsonEntry mirrors one entry of a Solidity JSON ABI.
type jsonEntry struct {
	Type   string         `json:"type"`
	Name   string         `json:"name"`
	Inputs []jsonArgument `json:"inputs"`
}

// ParseABI parses the functions of a Solidity JSON ABI.
func ParseABI(abiJSON string) ([]Method, error) {
	var entries []jsonEntry
	if err := json.Unmarshal([]byte(abiJSON), &entries); err != nil {
		return nil, fmt.Errorf("parse ABI: %w", err)
	}

	var methods []Method
	for _, e := range entries {
		// Entries without a type default to "function" per the ABI specification.
		if e.Type != "" && e.Type != "function" {
			continue
		}
		inputs, err := parseArguments(e.Inputs)
		if err != nil {
			return nil, fmt.Errorf("parse ABI function %q: %w", e.Name, err)
		}
		m := Method{Name: e.Name, Inputs: inputs}
		copy(m.Selector[:], keccak256([]byte(m.canonicalSignature()))[:selectorSize])
		methods = append(methods, m)
	}
	return methods, nil
}

func parseArguments(args []jsonArgument) ([]Argument, error) {
	out := make([]Argument, 0, len(args))
	for _, a := range args {
		t, err := parseType(a.Type, a.Components)
		if err != nil {
			return nil, err
		}
		out = append(out, Argument{Name: a.Name, Type: t})
	}
	return out, nil
}

// canonicalSignature returns the signature used to compute the selector, e.g. "transfer(address,uint256)".
func (m Method) canonicalSignature() string {
	types := make([]string, len(m.Inputs))
	for i, in := range m.Inputs {
		types[i] = in.Type.canonical()
	}
	return m.Name + "(" + strings.Join(types, ",") + ")"
}

// displaySignature returns a human-readable signature with parameter names, e.g. "transfer(address to, uint256 amount)".
func (m Method) displaySignature() string {
	params := make([]string, len(m.Inputs))
	for i, in := range m.Inputs {
		params[i] = strings.TrimSpace(in.Type.display + " " + in.Name)
	}
	return m.Name + "(" + strings.Join(params, ", ") + ")"
}

// Split separates hex calldata into its MethodID and 32-byte words without needing an ABI.
func Split(input string) (Raw, error) {
	data, err := decodeHex(input)
	if err != nil {
		return Raw{}, err
	}
	if len(data) < selectorSize {
		return Raw{}, ErrNoSelector
	}

	raw := Raw{MethodID: "0x" + hex.EncodeToString(data[:selectorSize])}
	args := data[selectorSize:]
	for i := 0; i < len(args); i += wordSize {
		raw.Words = append(raw.Words, hex.EncodeToString(args[i:min(i+wordSize, len(args))]))
	}
	return raw, nil
}

// Decode matches the input's MethodID against the given methods and decodes its parameters.
func Decode(methods []Method, input string) (*Call, error) {
	data, err := decodeHex(input)
	if err != nil {
		return nil, err
	}
	if len(data) < selectorSize {
		return nil, ErrNoSelector
	}

	var selector [selectorSize]byte
	copy(selector[:], data[:selectorSize])
	methodID := "0x" + hex.EncodeToString(selector[:])

	for _, m := range methods {
		if m.Selector != selector {
			continue
		}
		values, err := decodeTuple(componentTypes(m.Inputs), data[selectorSize:])
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", m.canonicalSignature(), err)
		}

		call := &Call{MethodID: methodID, Name: m.Name, Signature: m.displaySignature()}
		for i, in := range m.Inputs {
			call.Params = append(call.Params, Param{Name: in.Name, Type: in.Type.display, Value: values[i]})
		}
		return call, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUnknownMethod, methodID)
}

func decodeHex(input string) ([]byte, error) {
	data, err := hex.DecodeString(strings.TrimPrefix(input, "0x"))
	if err != nil {
		return nil, fmt.Errorf("invalid hex input: %w", err)
	}
	return data, nil
}

func keccak256(b []byte) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(b)
	return h.Sum(nil)
}

// decodeTuple decodes a sequence of values laid out as head/tail encoding, as used for
// function arguments, tuples and arrays.
func decodeTuple(types []Type, data []byte) ([]string, error) {
	values := make([]string, len(types))
	pos := 0
	for i, t := range types {
		if t.isDynamic() {
			off, err := readOffset(data, pos)
			if err != nil {
				return nil, err
			}
			if off > len(data) {
				return nil, fmt.Errorf("offset %d out of bounds (%d bytes)", off, len(data))
			}
			if values[i], err = decodeValue(t, data[off:]); err != nil {
				return nil, err
			}
			pos += wordSize
			continue
		}
		if pos > len(data) {
			return nil, fmt.Errorf("value at %d out of bounds (%d bytes)", pos, len(data))
		}
		var err error
		if values[i], err = decodeValue(t, data[pos:]); err != nil {
			return nil, err
		}
		pos += t.headSize()
	}
	return values, nil
}

// decodeValue decodes a single value whose encoding starts at data[0].
func decodeValue(t Type, data []byte) (string, error) {
	switch t.kind {
	case kindTuple:
		values, err := decodeTuple(componentTypes(t.components), data)
		if err != nil {
			return "", err
		}
		return "(" + strings.Join(values, ", ") + ")", nil
	case kindArray:
		return decodeList(*t.elem, t.length, data)
	case kindSlice:
		n, err := readOffset(data, 0)
		if err != nil {
			return "", err
		}
		return decodeList(*t.elem, n, data[wordSize:])
	case kindString, kindBytes:
		n, err := readOffset(data, 0)
		if err != nil {
			return "", err
		}
		if n > len(data)-wordSize {
			return "", fmt.Errorf("length %d out of bounds (%d bytes)", n, len(data)-wordSize)
		}
		b := data[wordSize : wordSize+n]
		if t.kind == kindString {
			return strconv.Quote(string(b)), nil
		}
		return "0x" + hex.EncodeToString(b), nil
	}

	word, err := readWord(data, 0)
	if err != nil {
		return "", err
	}
	switch t.kind {
	case kindAddress:
		return "0x" + hex.EncodeToString(word[wordSize-20:]), nil
	case kindBool:
		return strconv.FormatBool(new(big.Int).SetBytes(word).Sign() != 0), nil
	case kindUint:
		return new(big.Int).SetBytes(word).String(), nil
	case kindInt:
		v := new(big.Int).SetBytes(word)
		if word[0]&0x80 != 0 { // two's complement negative
			v.Sub(v, new(big.Int).Lsh(big.NewInt(1), wordSize*8))
		}
		return v.String(), nil
	case kindFixedBytes:
		return "0x" + hex.EncodeToString(word[:t.size]), nil
	default:
		return "", fmt.Errorf("unsupported type %s", t.display)
	}
}

func decodeList(elem Type, n int, data []byte) (string, error) {
	// Guard against absurd lengths from malformed input before allocating.
	if n > len(data) {
		return "", fmt.Errorf("array length %d out of bounds (%d bytes)", n, len(data))
	}
	types := make([]Type, n)
	for i := range n {
		types[i] = elem
	}
	values, err := decodeTuple(types, data)
	if err != nil {
		return "", err
	}
	return "[" + strings.Join(values, ", ") + "]", nil
}

func readWord(data []byte, pos int) ([]byte, error) {
	if pos < 0 || pos+wordSize > len(data) {
		return nil, fmt.Errorf("word at %d out of bounds (%d bytes)", pos, len(data))
	}
	return data[pos : pos+wordSize], nil
}

// readOffset reads a word used as an offset or length and checks that it fits in an int.
func readOffset(data []byte, pos int) (int, error) {
	word, err := readWord(data, pos)
	if err != nil {
		return 0, err
	}
	v := new(big.Int).SetBytes(word)
	// No valid offset or length can exceed the data it points into.
	if !v.IsInt64() || v.Int64() > int64(len(data)) {
		return 0, fmt.Errorf("offset or length %s out of bounds", v)
	}
	return int(v.Int64()), nil
}
