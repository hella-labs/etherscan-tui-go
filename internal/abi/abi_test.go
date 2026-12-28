package abi

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
)

func word(hexValue string) string {
	return strings.Repeat("0", 64-len(hexValue)) + hexValue
}

func mustParse(t *testing.T, abiJSON string) []Method {
	t.Helper()
	methods, err := ParseABI(abiJSON)
	if err != nil {
		t.Fatalf("ParseABI: %v", err)
	}
	return methods
}

func TestSelector(t *testing.T) {
	methods := mustParse(t, `[
		{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"amount","type":"uint256"}]},
		{"type":"event","name":"Transfer","inputs":[]},
		{"type":"function","name":"sam","inputs":[{"name":"","type":"bytes"},{"name":"","type":"bool"},{"name":"","type":"uint256[]"}]}
	]`)
	got := []string{hex.EncodeToString(methods[0].Selector[:]), hex.EncodeToString(methods[1].Selector[:])}
	want := []string{"a9059cbb", "a5643bf2"}
	if !slices.Equal(got, want) {
		t.Errorf("selectors = %v, want %v (events must be skipped)", got, want)
	}
}

func TestDecodeTransfer(t *testing.T) {
	methods := mustParse(t, `[{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"amount","type":"uint256"}]}]`)
	input := "0xa9059cbb" + word("dac17f958d2ee523a2206206994597c13d831ec7") + word("3e8")

	call, err := Decode(methods, input)
	if err != nil {
		t.Fatal(err)
	}
	if call.MethodID != "0xa9059cbb" || call.Signature != "transfer(address to, uint256 amount)" {
		t.Errorf("unexpected call header: %+v", call)
	}
	want := []Param{
		{Name: "to", Type: "address", Value: "0xdac17f958d2ee523a2206206994597c13d831ec7"},
		{Name: "amount", Type: "uint256", Value: "1000"},
	}
	if !slices.Equal(call.Params, want) {
		t.Errorf("params = %+v, want %+v", call.Params, want)
	}
}

// Vectors from the Solidity ABI specification.
func TestDecodeDynamicSpecExamples(t *testing.T) {
	t.Run("sam(bytes,bool,uint256[])", func(t *testing.T) {
		methods := mustParse(t, `[{"name":"sam","inputs":[{"name":"name","type":"bytes"},{"name":"flag","type":"bool"},{"name":"ids","type":"uint256[]"}]}]`)
		input := "0xa5643bf2" + word("60") + word("1") + word("a0") + word("4") +
			"6461766500000000000000000000000000000000000000000000000000000000" +
			word("3") + word("1") + word("2") + word("3")
		call, err := Decode(methods, input)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{call.Params[0].Value, call.Params[1].Value, call.Params[2].Value}
		if want := []string{"0x64617665", "true", "[1, 2, 3]"}; !slices.Equal(got, want) {
			t.Errorf("values = %v, want %v", got, want)
		}
	})

	t.Run("f(uint256,uint32[],bytes10,bytes)", func(t *testing.T) {
		methods := mustParse(t, `[{"type":"function","name":"f","inputs":[{"name":"a","type":"uint256"},{"name":"b","type":"uint32[]"},{"name":"c","type":"bytes10"},{"name":"d","type":"string"}]}]`)
		// The spec encodes d as bytes; string shares the same encoding.
		input := "0x8be65246" + word("123") + word("80") +
			"3132333435363738393000000000000000000000000000000000000000000000" +
			word("e0") + word("2") + word("456") + word("789") + word("d") +
			"48656c6c6f2c20776f726c642100000000000000000000000000000000000000"
		methods[0].Selector = [4]byte{0x8b, 0xe6, 0x52, 0x46} // selector of the bytes variant
		call, err := Decode(methods, input)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{call.Params[0].Value, call.Params[1].Value, call.Params[2].Value, call.Params[3].Value}
		if want := []string{"291", "[1110, 1929]", "0x31323334353637383930", `"Hello, world!"`}; !slices.Equal(got, want) {
			t.Errorf("values = %v, want %v", got, want)
		}
	})
}

func TestDecodeTuplesAndSigned(t *testing.T) {
	methods := mustParse(t, `[{"type":"function","name":"g","inputs":[
		{"name":"order","type":"tuple","components":[{"name":"maker","type":"address"},{"name":"amount","type":"uint256"}]},
		{"name":"delta","type":"int8"},
		{"name":"pairs","type":"tuple[]","components":[{"name":"id","type":"uint8"},{"name":"tag","type":"string"}]}
	]}]`)
	if sig := methods[0].canonicalSignature(); sig != "g((address,uint256),int8,(uint8,string)[])" {
		t.Fatalf("canonical signature = %s", sig)
	}

	sel := hex.EncodeToString(methods[0].Selector[:])
	input := "0x" + sel +
		word("1111111111111111111111111111111111111111") + word("5") + // static tuple inline
		strings.Repeat("f", 64) + // int8 -1
		word("80") + // offset to pairs
		word("1") + // pairs length
		word("20") + // offset to pairs[0] (dynamic tuple)
		word("7") + word("40") + word("2") + "6869" + strings.Repeat("0", 60)

	call, err := Decode(methods, input)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{call.Params[0].Value, call.Params[1].Value, call.Params[2].Value}
	want := []string{"(0x1111111111111111111111111111111111111111, 5)", "-1", `[(7, "hi")]`}
	if !slices.Equal(got, want) {
		t.Errorf("values = %v, want %v", got, want)
	}
	if call.Params[2].Type != "tuple[]" {
		t.Errorf("type = %s, want tuple[]", call.Params[2].Type)
	}
}

func TestDecodeErrors(t *testing.T) {
	methods := mustParse(t, `[{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"amount","type":"uint256"}]}]`)

	if _, err := Decode(methods, "0x12"); !errors.Is(err, ErrNoSelector) {
		t.Errorf("expected ErrNoSelector, got %v", err)
	}
	if _, err := Decode(methods, "0xdeadbeef"); !errors.Is(err, ErrUnknownMethod) {
		t.Errorf("expected ErrUnknownMethod, got %v", err)
	}
	if _, err := Decode(methods, "0xa9059cbb"+word("1")); err == nil {
		t.Error("expected error for truncated input")
	}
	if _, err := Decode(methods, "0xzz"); err == nil {
		t.Error("expected error for invalid hex")
	}

	dyn := mustParse(t, `[{"type":"function","name":"s","inputs":[{"name":"x","type":"string"}]}]`)
	sel := hex.EncodeToString(dyn[0].Selector[:])
	if _, err := Decode(dyn, "0x"+sel+strings.Repeat("f", 64)); err == nil {
		t.Error("expected error for huge offset")
	}
	if _, err := Decode(dyn, "0x"+sel+word("20")+word("ffff")); err == nil {
		t.Error("expected error for string length beyond data")
	}

	if _, err := ParseABI(`[{"type":"function","name":"x","inputs":[{"name":"a","type":"fixed128x18"}]}]`); err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestParseTypeMatrix(t *testing.T) {
	valid := []string{
		"address", "bool", "string", "bytes", "bytes10", "function",
		"uint", "uint8", "int16", "address[]", "uint256[2]",
		"tuple", "tuple[]", "tuple[3]",
	}
	for _, typeName := range valid {
		t.Run(typeName, func(t *testing.T) {
			typ, err := parseType(typeName, nil)
			if err != nil {
				t.Fatalf("parseType(%q): %v", typeName, err)
			}
			if typ.display == "" && typ.kind != kindUint && typ.kind != kindInt {
				t.Fatalf("parseType(%q) returned no display name", typeName)
			}
			_ = typ.canonical()
			_ = typ.isDynamic()
			_ = typ.headSize()
		})
	}

	invalid := []string{
		"mystery", "bytes33", "bytesx", "uint7", "uint257",
		"int256x", "address[-1]", "address[x]",
	}
	for _, typeName := range invalid {
		if _, err := parseType(typeName, nil); err == nil {
			t.Errorf("parseType(%q) should fail", typeName)
		}
	}
}

func TestSplit(t *testing.T) {
	raw, err := Split("0xa9059cbb" + word("1") + "abcd")
	if err != nil {
		t.Fatal(err)
	}
	if raw.MethodID != "0xa9059cbb" || len(raw.Words) != 2 || raw.Words[0] != word("1") || raw.Words[1] != "abcd" {
		t.Errorf("unexpected split: %+v", raw)
	}
	if _, err := Split("0x01"); !errors.Is(err, ErrNoSelector) {
		t.Errorf("expected ErrNoSelector, got %v", err)
	}
}
