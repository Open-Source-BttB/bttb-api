package tools

import (
	"context"
	"fmt"
)

const CalculatorToolName string = "calculator"
const CalculatorToolDescription string = "A simple calculator on ints"

const CalculatorJSONSchema string = `{
	"title": "` + CalculatorToolName + `",
	"description": "` + CalculatorToolDescription + `",
	"type": "object",
	"properties": {
	  "a": {
		"description": "The first operand",
		"type": "number"
	  },
	  "b": {
		"description": "The first operand",
		"type": "number"
	  },
	  "operation": {
		"description": "The operation to perform. One of [add, multiply]",
		"type": "string"
	  }
	},
	"required": [
	  "operation",
	  "a",
	  "b"
	]
  }`

type calculatorParams struct {
	Operation string `json:"operation"`
	A         int    `json:"a"`
	B         int    `json:"b"`
}

// calculator is a simple tool that can be used by an LLM
func Calculator(ctx context.Context, args *calculatorParams) (interface{}, error) {
	println("Tool call!")
	op := args.Operation
	a := args.A
	b := args.B

	switch op {
	case "add":
		return a + b, nil
	case "multiply":
		return a * b, nil
	default:
		return nil, fmt.Errorf("unsupported operation: %s", op)
	}
}
