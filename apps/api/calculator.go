package main

import (
	"math/big"
	"regexp"
	"strings"
)

var calcCommand = regexp.MustCompile(`^(?:(?:open|launch) (?:the )?calculator,? (?:and |& )?)?(?:calculate|compute|what is|what's) +(.+)$`)
var mathWords = strings.NewReplacer("multiplied by", "*", "multiply by", "*", "times", "*", "into", "*", "×", "*", "x", "*", "divided by", "/", "divide by", "/", "÷", "/", "plus", "+", "minus", "-", "−", "-")
var numericTerm = regexp.MustCompile(`^([+*/-]?) *(-? *[0-9]{1,24}(?:\.[0-9]{1,12})?)`)

// Parse a bounded arithmetic grammar. Accumulate products before adding terms.
func calculationStep(raw string) (desktopStep, bool) {
	s := strings.ToLower(spokenRequest.ReplaceAllString(strings.TrimRight(raw, "?!. "), ""))
	match := calcCommand.FindStringSubmatch(s)
	if match == nil {
		return desktopStep{}, false
	}
	rest := strings.TrimSpace(mathWords.Replace(match[1]))
	sum, term := new(big.Rat), new(big.Rat)
	count := 0
	for rest != "" {
		parts := numericTerm.FindStringSubmatch(rest)
		if parts == nil || count >= 32 {
			return desktopStep{}, false
		}
		op := parts[1]
		if count == 0 && op == "" {
			op = "+"
		}
		if op == "" || (count == 0 && (op == "*" || op == "/")) {
			return desktopStep{}, false
		}
		value, ok := new(big.Rat).SetString(strings.ReplaceAll(parts[2], " ", ""))
		if !ok {
			return desktopStep{}, false
		}
		switch op {
		case "+", "-":
			sum.Add(sum, term)
			term.Set(value)
			if op == "-" {
				term.Neg(term)
			}
		case "*":
			term.Mul(term, value)
		case "/":
			if value.Sign() == 0 {
				return desktopStep{}, false
			}
			term.Quo(term, value)
		}
		count++
		rest = strings.TrimSpace(rest[len(parts[0]):])
	}
	if count < 2 {
		return desktopStep{}, false
	}
	sum.Add(sum, term)
	result := strings.TrimRight(strings.TrimRight(sum.FloatString(10), "0"), ".")
	if len(result) > 80 {
		return desktopStep{}, false
	}
	if rounded, ok := new(big.Rat).SetString(result); ok && rounded.Cmp(sum) != 0 {
		result = "approximately " + result
	}
	step := desktopStep{Operation: "calculate", Text: "The answer is " + result + "."}
	if strings.HasPrefix(s, "open ") || strings.HasPrefix(s, "launch ") {
		step.App = "Calculator"
	}
	return step, true
}
