package layout

import (
	"testing"

	"github.com/yuu-biz/ims-practice/slides/internal/deck"
)

// Every basis that a scene can name says what the diagram is drawn from,
// in each language of the decks.
func TestEveryBasisHasANoteInBothLanguages(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		for _, basis := range []deck.Basis{deck.BasisRepository, deck.BasisStandard, deck.BasisCode, deck.BasisIllustration} {
			if BasisWords[lang][basis] == "" {
				t.Errorf("no note under a %s diagram in %s", basis, lang)
			}
		}
	}
}
