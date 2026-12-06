package main

import (
	"math/big"
	"strconv"
)

type valueKind string

const (
	intKind  valueKind = "integer"
	boolKind valueKind = "Boolean"
)

type Value struct {
	kind   valueKind
	number *big.Int
	truth  bool
}

func intValue(n *big.Int) Value {
	return Value{
		kind:   intKind,
		number: n,
	}
}

func boolValue(b bool) Value {
	return Value{
		kind:  boolKind,
		truth: b,
	}
}

func (v Value) String() string {
	switch v.kind {
	case intKind:
		return v.number.String()
	case boolKind:
		return strconv.FormatBool(v.truth)
	default:
		return ""
	}

}
