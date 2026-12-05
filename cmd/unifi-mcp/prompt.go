package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// prompter asks questions on out and reads answers from in.
type prompter struct {
	in   *bufio.Reader
	out  io.Writer
	term terminal
}

var errNoInput = errors.New("no input")

func (p *prompter) line(question, def string) (string, error) {
	if def != "" {
		_, _ = fmt.Fprintf(p.out, "%s [%s]: ", question, def)
	} else {
		_, _ = fmt.Fprintf(p.out, "%s: ", question)
	}
	s, err := p.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || s == "") {
		return "", errNoInput
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return def, nil
	}
	return s, nil
}

// yesNo returns true only for an explicit yes. The default is no.
func (p *prompter) yesNo(question string) (bool, error) {
	ans, err := p.line(question+" [y/N]", "")
	if err != nil {
		return false, err
	}
	switch strings.ToLower(ans) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}

// secret reads a value without echo.
func (p *prompter) secret(question string) (string, error) {
	_, _ = fmt.Fprintf(p.out, "%s: ", question)
	s, err := p.term.ReadPassword()
	_, _ = fmt.Fprintln(p.out)
	if err != nil {
		return "", errNoInput
	}
	return strings.TrimSpace(s), nil
}
