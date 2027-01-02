package main

import (
	"fmt"
	"math"
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// measured is a question with the answers to its variants.
type measured struct {
	question

	variants []answer
}

// defects says why a question cannot stay as it is: nothing for one that z3 does not decide,
// because that is reported to the user already. An unrelated change of a program changes the
// steps of a proof, and a proof that then reaches its limit is lost.
func (current *measured) defects() []string {
	if !current.isDecided() {
		return nil
	}

	var defects []string

	lost := slices.DeleteFunc(slices.Clone(current.variants), current.isProof)
	if len(lost) > settings.EmptyLength {
		defects = append(defects, fmt.Sprintf(
			"%d of %d variants find no proof: %s", len(lost), len(current.variants), lost[settings.FirstElement].status,
		))
	}

	allowed := settings.LargestShareOfLimit * float64(current.limit())

	steps := current.steps()
	if most := slices.Max(steps); most > allowed {
		defects = append(defects, fmt.Sprintf(
			"it takes %.0f steps, more than %.0f, the allowed share of its limit of %d", most, allowed, current.limit(),
		))
	}

	found := spreadOf(steps)
	if variation := found.deviation / found.mean; variation > settings.LargestVariation &&
		found.mean+settings.DeviationsBelowLimit*found.deviation > allowed {
		defects = append(defects, fmt.Sprintf(
			"its steps vary by %.2f of their mean %.0f, more than %.2f, and come near its limit of %d",
			variation, found.mean, settings.LargestVariation, current.limit(),
		))
	}

	return defects
}

// isDecided reports whether z3 gave an answer that counts to the question of the plugin. The
// plugin asks the question with the sums after any answer but a proof of the one without them.
func (current *measured) isDecided() bool {
	return current.first.status == unsatisfiable ||
		current.first.status == satisfiable && current.limit() != settings.WithoutSumsLimit
}

// steps are the steps of the question and of its variants.
func (current *measured) steps() []float64 {
	steps := make([]float64, settings.EmptyLength, len(current.variants)+settings.BrittlenessVariants)
	steps = append(steps, float64(current.first.steps))

	for _, variant := range current.variants {
		steps = append(steps, float64(variant.steps))
	}

	return steps
}

// spread is the mean of some numbers and their standard deviation.
type spread struct{ mean, deviation float64 }

func spreadOf(numbers []float64) spread {
	count := float64(len(numbers))

	var sum float64
	for _, number := range numbers {
		sum += number
	}

	mean := sum / count

	var squares float64
	for _, number := range numbers {
		squares += (number - mean) * (number - mean)
	}

	return spread{mean: mean, deviation: math.Sqrt(squares / count)}
}
