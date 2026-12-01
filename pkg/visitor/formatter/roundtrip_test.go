package formatter_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rectorphp/php-parser-in-go/pkg/ast"
	"github.com/rectorphp/php-parser-in-go/pkg/conf"
	"github.com/rectorphp/php-parser-in-go/pkg/parser"
	"github.com/rectorphp/php-parser-in-go/pkg/version"
	"github.com/rectorphp/php-parser-in-go/pkg/visitor/formatter"
	"github.com/rectorphp/php-parser-in-go/pkg/visitor/printer"
)

// format parses src, lays it out from scratch and prints it.
func format(test *testing.T, src string) string {
	test.Helper()
	ver, err := version.New("8.4")
	if err != nil {
		test.Fatal(err)
	}
	root, err := parser.Parse([]byte(src), conf.Config{Version: ver})
	if err != nil {
		test.Fatal(err)
	}
	root.Accept(formatter.NewFormatter())
	var buffer bytes.Buffer
	root.(*ast.Root).Accept(printer.NewPrinter(&buffer))
	return buffer.String()
}

func TestFormatter_KeepsNowdoc(test *testing.T) {
	got := format(test, "<?php $a = <<<'TXT'\nval $x \\t end\nTXT;\n")
	expected := "<?php\n\n$a = <<<'TXT'\nval $x \\t end\nTXT;\n"
	if got != expected {
		test.Errorf("\nexpected: %q\ngot: %q\n", expected, got)
	}
}

func TestFormatter_KeepsHeredocLabel(test *testing.T) {
	got := format(test, "<?php $a = <<<TXT\nEOT; x\nTXT;\n")
	expected := "<?php\n\n$a = <<<TXT\nEOT; x\nTXT;\n"
	if got != expected {
		test.Errorf("\nexpected: %q\ngot: %q\n", expected, got)
	}
}

func TestFormatter_NewlineAfterCloseTag(test *testing.T) {
	got := format(test, "<?php echo 1; ?>\n\nX<?php echo 2;")
	expected := "<?php\n\necho 1;?>\n\nX<?php echo 2;"
	if got != expected {
		test.Errorf("\nexpected: %q\ngot: %q\n", expected, got)
	}
}

// print lays out a tree built without tokens and prints it.
func print(root *ast.Root) string {
	root.Accept(formatter.NewFormatter())
	var buffer bytes.Buffer
	root.Accept(printer.NewPrinter(&buffer))
	return buffer.String()
}

func echo(value string) ast.Vertex {
	return &ast.StmtEcho{Exprs: []ast.Vertex{&ast.ScalarLnumber{Value: []byte(value)}}}
}

func variable(name string) ast.Vertex {
	return &ast.ExprVariable{Name: &ast.Identifier{Value: []byte("$" + name)}}
}

func TestFormatter_BracesDanglingElse(test *testing.T) {
	inner := &ast.StmtIf{Cond: variable("a"), Stmt: echo("1")}
	loop := &ast.StmtWhile{Cond: variable("b"), Stmt: &ast.StmtIf{Cond: variable("c"), Stmt: echo("2")}}
	root := &ast.Root{Stmts: []ast.Vertex{
		&ast.StmtIf{Cond: variable("p"), Stmt: inner, Else: &ast.StmtElse{Stmt: echo("3")}},
		&ast.StmtIf{
			Cond:   variable("q"),
			Stmt:   echo("4"),
			ElseIf: []ast.Vertex{&ast.StmtElseIf{Cond: variable("r"), Stmt: loop}},
			Else:   &ast.StmtElse{Stmt: echo("5")},
		},
	}}
	got := print(root)
	expected := "<?php\n\nif ($p) {\n    if ($a) echo 1;\n} else echo 3;\nif ($q) echo 4; elseif ($r) {\n    while($b) if ($c) echo 2;\n} else echo 5;"
	if got != expected {
		test.Errorf("\nexpected: %q\ngot: %q\n", expected, got)
	}
}

// Before PHP 7.3 nothing may follow a heredoc's closing label on its line
// but a semicolon.
func TestFormatter_HeredocArgumentEndsLine(test *testing.T) {
	got := format(test, "<?php echo strtoupper(<<<EOT\nabc\nEOT\n), 1;")
	expected := "<?php\n\necho strtoupper(<<<EOT\nabc\nEOT\n), 1;"
	if got != expected {
		test.Errorf("\nexpected: %q\ngot: %q\n", expected, got)
	}
}

// Adjacent HTML prints as the text it is, without a separator.
func TestFormatter_AdjacentHTML(test *testing.T) {
	root := &ast.Root{Stmts: []ast.Vertex{
		&ast.StmtInlineHtml{Value: []byte("<b>Hello")},
		&ast.StmtInlineHtml{Value: []byte("World</b>")},
	}}
	got := print(root)
	expected := "<b>HelloWorld</b>"
	if got != expected {
		test.Errorf("\nexpected: %q\ngot: %q\n", expected, got)
	}
}

// TestFormatter_OpenTagWithoutStatements formats a file of comments alone
// as it formats its output: one open tag, the comments after it.
func TestFormatter_OpenTagWithoutStatements(test *testing.T) {
	for _, src := range []string{"<?php\n#comment\n", "<?php /* c */", "<?php\n// a\n// b\n", "<?php\n"} {
		once := format(test, src)
		twice := format(test, once)
		if twice != once {
			test.Errorf("%q: formatted %q, then %q", src, once, twice)
		}
		if strings.Count(once, "<?php") != 1 {
			test.Errorf("%q: formatted %q", src, once)
		}
		comments := strings.TrimLeft(strings.TrimPrefix(src, "<?php"), " \n")
		if strings.TrimLeft(strings.TrimPrefix(once, "<?php"), " \n") != comments {
			test.Errorf("%q: formatted %q", src, once)
		}
	}
}

// TestFormatter_OpenTagOfRemovedStatements formats a file whose statements
// a visitor removed, with the open tag they held, as a file of its
// comments alone.
func TestFormatter_OpenTagOfRemovedStatements(test *testing.T) {
	ver, err := version.New("8.4")
	if err != nil {
		test.Fatal(err)
	}
	root, err := parser.Parse([]byte("<?php\necho 1;\n#comment\n"), conf.Config{Version: ver})
	if err != nil {
		test.Fatal(err)
	}
	root.(*ast.Root).Stmts = nil
	root.Accept(formatter.NewFormatter())
	var buffer bytes.Buffer
	root.(*ast.Root).Accept(printer.NewPrinter(&buffer))
	if got := buffer.String(); got != format(test, "<?php\n#comment\n") || got != format(test, got) {
		test.Errorf("formatted %q", got)
	}
}
