package rules

import (
	"go/ast"
	"go/parser"
	"go/types"
	"testing"
)

func TestCmdFieldReadsAKeyedAndAPositionalElement(t *testing.T) {
	for src, want := range map[string]string{
		`Cmd{Name: "git", Dir: d}`: `"git"`,
		`Cmd{"git", args}`:         `"git"`,
		`Cmd{Dir: d}`:              "",
		`Cmd{}`:                    "",
	} {
		expr, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		lit, ok := expr.(*ast.CompositeLit)
		if !ok {
			t.Fatalf("%s is no literal", src)
		}
		got := ""
		if e := cmdField(lit, cmdNameField, 0); e != nil {
			got = types.ExprString(e)
		}
		if got != want {
			t.Errorf("%s: the name is %q, want %q", src, got, want)
		}
	}
}
